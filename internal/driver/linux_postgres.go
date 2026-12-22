package driver

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (d *LinuxDriver) isPostgresInstalled() bool {
	_, err := exec.LookPath("psql")
	return err == nil
}

func (d *LinuxDriver) GetPostgresStatus() (*PostgresStatus, error) {
	d.mu.RLock()
	instRun := d.pgInstallRunning
	instLog := d.pgInstallLog.String()
	d.mu.RUnlock()

	st := &PostgresStatus{
		Installed:      d.isPostgresInstalled(),
		Host:           "127.0.0.1",
		Port:           5432,
		PHPExtensions:  detectPHPExtVersions("pgsql"),
		InstallRunning: instRun,
		InstallLog:     instLog,
	}
	if !st.Installed {
		return st, nil
	}
	if out, err := runCmd(3*time.Second, "psql", "--version"); err == nil {
		re := regexp.MustCompile(`([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
		if m := re.FindStringSubmatch(out); len(m) > 1 {
			st.Version = m[1]
		}
	}
	if act, err := runCmd(3*time.Second, "systemctl", "is-active", "postgresql"); err == nil && strings.TrimSpace(act) == "active" {
		st.Active = true
	}
	return st, nil
}

func (d *LinuxDriver) appendPGLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pgInstallLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.pgInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) InstallPostgres() error {
	d.mu.Lock()
	if d.pgInstallRunning {
		d.mu.Unlock()
		return errors.New("PostgreSQL kurulumu zaten devam ediyor")
	}
	d.pgInstallRunning = true
	d.pgInstallLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.pgInstallRunning = false
			d.mu.Unlock()
		}()

		d.appendPGLog("=== [PostgreSQL] postgresql, postgresql-contrib ve PHP/LSPHP pgsql eklentileri kuruluyor ===")
		script := `set -u
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y postgresql postgresql-contrib
systemctl enable --now postgresql

echo "=== PHP & LSPHP PostgreSQL (pgsql / pdo_pgsql) eklentileri kuruluyor ==="
for v in 7.4 8.1 8.2 8.3 8.4 8.5 8.6; do
  if [ -x "/usr/bin/php${v}" ]; then
    if apt-cache show "php${v}-pgsql" >/dev/null 2>&1; then
      apt-get install -y "php${v}-pgsql" || true
      systemctl is-active --quiet "php${v}-fpm" && systemctl restart "php${v}-fpm" || true
    fi
  fi
done
for short in 74 81 82 83 84 85 86; do
  if [ -d "/usr/local/lsws/lsphp${short}" ]; then
    apt-cache show "lsphp${short}-pgsql" >/dev/null 2>&1 && apt-get install -y "lsphp${short}-pgsql" || true
  fi
done
[ -x /usr/local/lsws/bin/lswsctrl ] && /usr/local/lsws/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/lsws/bin/lswsctrl reload || true
[ -x /usr/local/ols/bin/lswsctrl ] && /usr/local/ols/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/ols/bin/lswsctrl reload || true

psql --version
systemctl is-active postgresql
echo "=== PostgreSQL basariyla kuruldu ve aktif edildi! ==="`

		out, err := runBashWithLog(10*time.Minute, script)
		d.appendPGLog(tailString(out, 3000))
		if err != nil {
			d.appendPGLog("HATA (PostgreSQL): " + err.Error())
		}
	}()

	return nil
}

func (d *LinuxDriver) ControlPostgres(action string) error {
	if !d.isPostgresInstalled() {
		return errors.New("PostgreSQL henuz kurulu degil")
	}
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "start", "stop", "restart":
		_, err := runCmd(20*time.Second, "systemctl", action, "postgresql")
		return err
	default:
		return fmt.Errorf("gecersiz islem: %s", action)
	}
}

func (d *LinuxDriver) execPSQL(sql string) (string, error) {
	cmd := exec.Command("su", "-", "postgres", "-c", "psql -v ON_ERROR_STOP=1 -t -A")
	cmd.Stdin = strings.NewReader(sql)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

func escapePGString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func (d *LinuxDriver) GetPostgresStats() (map[string]DatabaseInfo, error) {
	res := make(map[string]DatabaseInfo)
	if !d.isPostgresInstalled() {
		return res, nil
	}
	sql := `SELECT datname, ROUND(pg_database_size(datname)::numeric / 1048576.0, 2) FROM pg_database WHERE datistemplate = false;`
	out, err := d.execPSQL(sql)
	if err != nil {
		return res, nil
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) >= 2 {
			mb, _ := strconv.ParseFloat(parts[1], 64)
			res[parts[0]] = DatabaseInfo{
				Name:   parts[0],
				SizeMB: mb,
			}
		}
	}
	return res, nil
}

func (d *LinuxDriver) CreatePostgresDatabase(dbName, username, password string) error {
	if !d.isPostgresInstalled() {
		return errors.New("PostgreSQL kurulu degil — once PostgreSQL servisini kurun")
	}
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	if err := ValidateDBIdent(username); err != nil {
		return err
	}
	if len(password) < 6 {
		return errors.New("veritabani sifresi en az 6 karakter olmalidir")
	}
	escPass := escapePGString(password)
	// Create role if not exists, or update password; then create database owned by role
	roleSQL := fmt.Sprintf(`DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = '%s') THEN
    CREATE ROLE "%s" LOGIN PASSWORD '%s';
  ELSE
    ALTER ROLE "%s" WITH LOGIN PASSWORD '%s';
  END IF;
END
$$;`, username, username, escPass, username, escPass)
	if out, err := d.execPSQL(roleSQL); err != nil {
		return fmt.Errorf("PostgreSQL kullanicisi olusturulamadi: %s", out)
	}
	dbSQL := fmt.Sprintf(`CREATE DATABASE "%s" OWNER "%s" ENCODING 'UTF8';`, dbName, username)
	if out, err := d.execPSQL(dbSQL); err != nil {
		return fmt.Errorf("PostgreSQL veritabani olusturulamadi: %s", out)
	}
	grantSQL := fmt.Sprintf(`GRANT ALL PRIVILEGES ON DATABASE "%s" TO "%s";`, dbName, username)
	_, _ = d.execPSQL(grantSQL)
	return nil
}

func (d *LinuxDriver) ChangePostgresPassword(username, password string) error {
	if !d.isPostgresInstalled() {
		return errors.New("PostgreSQL kurulu degil")
	}
	if err := ValidateDBIdent(username); err != nil {
		return err
	}
	if len(password) < 6 {
		return errors.New("sifre en az 6 karakter olmalidir")
	}
	sql := fmt.Sprintf(`ALTER ROLE "%s" WITH PASSWORD '%s';`, username, escapePGString(password))
	if out, err := d.execPSQL(sql); err != nil {
		return fmt.Errorf("PostgreSQL sifresi guncellenemedi: %s", out)
	}
	return nil
}

func (d *LinuxDriver) ExportPostgresSQL(dbName string) ([]byte, error) {
	if !d.isPostgresInstalled() {
		return nil, errors.New("PostgreSQL kurulu degil")
	}
	if err := ValidateDBIdent(dbName); err != nil {
		return nil, err
	}
	cmd := exec.Command("su", "-", "postgres", "-c", fmt.Sprintf("pg_dump --clean --if-exists %q", dbName))
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("pg_dump hatasi: %s", strings.TrimSpace(errBuf.String()))
	}
	return out.Bytes(), nil
}

func (d *LinuxDriver) DeletePostgresDatabase(dbName, username string) error {
	if !d.isPostgresInstalled() {
		return nil
	}
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	termSQL := fmt.Sprintf(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '%s' AND pid <> pg_backend_pid();`, dbName)
	_, _ = d.execPSQL(termSQL)
	dropDB := fmt.Sprintf(`DROP DATABASE IF EXISTS "%s";`, dbName)
	if out, err := d.execPSQL(dropDB); err != nil {
		return fmt.Errorf("PostgreSQL veritabani silinemedi: %s", out)
	}
	if username != "" && ValidateDBIdent(username) == nil && username != "postgres" {
		_, _ = d.execPSQL(fmt.Sprintf(`DROP ROLE IF EXISTS "%s";`, username))
	}
	return nil
}
