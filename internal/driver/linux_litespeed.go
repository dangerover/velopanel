package driver

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"velopanel/internal/store"
)

const (
	lswsBin        = "/usr/local/lsws/bin/lshttpd"
	lswsCtrl       = "/usr/local/lsws/bin/lswsctrl"
	lswsConfDir    = "/usr/local/lsws/conf"
	lswsMasterConf = "/etc/velopanel/litespeed/httpd.conf"
	lswsSitesDir   = "/etc/velopanel/litespeed/sites"
)

func (d *LinuxDriver) SetActiveEngine(engine string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch engine {
	case "litespeed", "openlitespeed":
		d.activeEngine = engine
	default:
		d.activeEngine = "nginx"
	}
}

func (d *LinuxDriver) GetActiveEngine() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.activeEngine == "" {
		return "nginx"
	}
	return d.activeEngine
}

func (d *LinuxDriver) isLiteSpeedInstalled() bool {
	_, err := os.Stat(lswsBin)
	return err == nil
}

func (d *LinuxDriver) isLiteSpeedActive() bool {
	if !d.isLiteSpeedInstalled() {
		return false
	}
	exe := readLSHTTPDExePath()
	if exe != "" {
		return strings.HasPrefix(exe, "/usr/local/lsws/")
	}
	if out, err := runCmd(3*time.Second, "systemctl", "is-active", "lshttpd"); err == nil && strings.TrimSpace(out) == "active" {
		return true
	}
	return false
}

func (d *LinuxDriver) detectLSPHPVersions() []string {
	var found []string
	for _, v := range supportedPHPVersions {
		short := strings.ReplaceAll(v, ".", "")
		if _, err := os.Stat(fmt.Sprintf("/usr/local/lsws/lsphp%s/bin/lsphp", short)); err == nil {
			found = append(found, v)
		}
	}
	return found
}

func (d *LinuxDriver) GetLiteSpeedStatus() (*LiteSpeedStatus, error) {
	d.mu.RLock()
	installRunning := d.lsInstallRunning
	installLog := d.lsInstallLog.String()
	engine := d.activeEngine
	if engine == "" {
		engine = "nginx"
	}
	d.mu.RUnlock()

	st := &LiteSpeedStatus{
		Installed:      d.isLiteSpeedInstalled(),
		Active:         d.isLiteSpeedActive(),
		WebEngine:      engine,
		WebAdminPort:   7080,
		QUICEnabled:    true,
		LSPHPVersions:  d.detectLSPHPVersions(),
		InstallRunning: installRunning,
		InstallLog:     installLog,
		LicenseType:    "missing",
		LicenseStatus:  "Not installed",
	}

	if !st.Installed {
		return st, nil
	}

	if out, err := runCmd(4*time.Second, lswsBin, "-v"); err == nil {
		first := strings.Split(strings.TrimSpace(out), "\n")[0]
		st.Version = first
		if strings.Contains(strings.ToLower(out), "enterprise") {
			st.Edition = "Enterprise"
		} else {
			st.Edition = "LiteSpeed"
		}
	}

	serialBytes, err := os.ReadFile(filepath.Join(lswsConfDir, "serial.no"))
	if err == nil {
		serial := strings.TrimSpace(string(serialBytes))
		st.SerialMasked = MaskSerial(serial)
		if strings.EqualFold(serial, "TRIAL") {
			st.LicenseType = "trial"
		} else if serial != "" {
			st.LicenseType = "enterprise"
		}
	}

	if _, err := os.Stat(filepath.Join(lswsConfDir, "license.key")); err == nil {
		if st.LicenseType == "trial" {
			st.LicenseStatus = "Active (15-Day Enterprise Trial)"
		} else {
			st.LicenseStatus = "Active (LiteSpeed Enterprise Licensed)"
		}
	} else if _, err := os.Stat(filepath.Join(lswsConfDir, "trial.key")); err == nil {
		st.LicenseType = "trial"
		st.LicenseStatus = "Active (15-Day Enterprise Trial)"
	} else {
		st.LicenseStatus = "No license key found"
	}

	return st, nil
}

func (d *LinuxDriver) appendLSLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lsInstallLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.lsInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) InstallLiteSpeed(serial, adminPass string, installLSPHP bool) error {
	if err := ValidateLiteSpeedSerial(serial); err != nil {
		return err
	}
	if len(strings.TrimSpace(adminPass)) < 6 {
		return errors.New("WebAdmin sifresi en az 6 karakter olmalidir")
	}

	d.mu.Lock()
	if d.lsInstallRunning {
		d.mu.Unlock()
		return errors.New("LiteSpeed Enterprise kurulumu zaten devam ediyor")
	}
	d.lsInstallRunning = true
	d.lsInstallLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.lsInstallRunning = false
			d.mu.Unlock()
		}()

		d.appendLSLog("=== [1/4] LiteSpeed Enterprise kurulumu baslatiliyor ===")
		_ = os.MkdirAll(lswsSitesDir, 0755)
		_ = os.MkdirAll("/var/log/lsws", 0755)
		_ = os.MkdirAll("/var/cache/lsws", 0755)

		// Install LiteSpeed Debian/Ubuntu repository + LSPHP packages
		if installLSPHP {
			d.appendLSLog("=== [2/4] LiteSpeed reposu ve LSPHP (7.4, 8.1, 8.2, 8.3, 8.4, 8.5, 8.6) kuruluyor ===")
			repoScript := `export DEBIAN_FRONTEND=noninteractive
wget -qO - https://rpms.litespeedtech.com/debian/enable_lst_debian_repo.sh | bash
apt-get update -y
for v in 74 81 82 83 84 85 86; do
  if apt-cache show lsphp${v} >/dev/null 2>&1; then
    apt-get install -y lsphp${v} lsphp${v}-common lsphp${v}-mysql lsphp${v}-curl lsphp${v}-intl || true
    apt-get install -y lsphp${v}-opcache lsphp${v}-imagick || true
  fi
done`
			if out, err := runBashWithLog(10*time.Minute, repoScript); err != nil {
				d.appendLSLog("LSPHP repo uyarisi: " + err.Error())
			} else {
				d.appendLSLog(tailString(out, 2500))
			}
		}

		// Install LiteSpeed Enterprise non-interactively using official package + functions.sh
		d.appendLSLog("=== [3/4] LiteSpeed Web Server Enterprise indiriliyor ve kuruluyor ===")
		installCmd := fmt.Sprintf(`set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
WORK_DIR="/tmp/lsws-install"
rm -rf "$WORK_DIR" /lsws-* /lsws-latest.tar.gz
mkdir -p "$WORK_DIR"
cd "$WORK_DIR"

LATEST_VER=$(curl -fsSL http://update.litespeedtech.com/ws/latest.php | head -n 1 | tr -dc '0-9.')
MAJOR_VER=$(echo "$LATEST_VER" | cut -d. -f1)
ARCH=$(uname -m)
echo "Indiriliyor: LiteSpeed Enterprise v${LATEST_VER} (${ARCH})"
curl -fsSL -o lsws-latest.tar.gz "https://www.litespeedtech.com/packages/${MAJOR_VER}.0/lsws-${LATEST_VER}-ent-${ARCH}-linux.tar.gz"
tar -xzf lsws-latest.tar.gz
cd "lsws-${LATEST_VER}"

SERIAL=%q
ADMIN_PASS_PLAIN=%q

if [ "${SERIAL^^}" = "TRIAL" ]; then
  echo "15 gunluk resmi Enterprise deneme anahtari indiriliyor..."
  curl -fsSL -o trial.key "https://license.litespeedtech.com/reseller/trial.key" || \
    curl -fsSL -o trial.key "https://license2.litespeedtech.com/reseller/trial.key"
  ./bin/lshttpd -t
else
  echo "${SERIAL}" > serial.no
  echo "Enterprise lisans anahtari kaydediliyor (lshttpd -r)..."
  ./bin/lshttpd -r
  ./bin/lshttpd -t
fi

# Non-interactive installation using official functions.sh
export LSWS_HOME="/usr/local/lsws"
set +e +u +o pipefail
. ./functions.sh
init
LSWS_HOME="/usr/local/lsws"
INSTALL_TYPE="reinstall"
HOST_PANEL=""
WS_USER="www-data"
WS_GROUP="www-data"
DIR_OWN="www-data:www-data"
CONF_OWN="www-data:www-data"
HTTP_PORT="8088"
ADMIN_PORT="7080"
ADMIN_USER="admin"
ADMIN_EMAIL="root@localhost"
ENABLE_CHROOT=0
CHROOT_PATH="/"
SETUP_PHP=1
PHP_SUFFIX="php"
SET_LOGIN=1

# Generate secure htpasswd hash for WebAdmin
HASH=$(php -r 'echo password_hash($argv[1], PASSWORD_BCRYPT);' -- "$ADMIN_PASS_PLAIN" 2>/dev/null || openssl passwd -6 "$ADMIN_PASS_PLAIN")
printf 'admin:%%s\n' "$HASH" > "$LSINSTALL_DIR/admin/conf/htpasswd"

buildConfigFiles
installation

# Install license files into LSWS conf
if [ -f "$LSINSTALL_DIR/serial.no" ]; then
  cp -f "$LSINSTALL_DIR/serial.no" "$LSWS_HOME/conf/serial.no"
  chmod 600 "$LSWS_HOME/conf/serial.no"
fi
if [ -f "$LSINSTALL_DIR/license.key" ]; then
  cp -f "$LSINSTALL_DIR/license.key" "$LSWS_HOME/conf/license.key"
  chmod 600 "$LSWS_HOME/conf/license.key"
fi
if [ -f "$LSINSTALL_DIR/trial.key" ]; then
  cp -f "$LSINSTALL_DIR/trial.key" "$LSWS_HOME/conf/trial.key"
  chmod 644 "$LSWS_HOME/conf/trial.key"
fi

# Install systemd service
"$LSWS_HOME/admin/misc/rc-inst.sh" || true
rm -rf "$WORK_DIR"

if [ ! -x /usr/local/lsws/bin/lshttpd ]; then
  echo "HATA: /usr/local/lsws/bin/lshttpd olusturulamadi"
  exit 1
fi
/usr/local/lsws/bin/lshttpd -v
`, shellSafe(serial), adminPass)
		if out, err := runBashWithLog(8*time.Minute, installCmd); err != nil {
			d.appendLSLog("KURULUM HATASI: " + err.Error())
			d.appendLSLog(tailString(out, 3000))
			return
		} else {
			d.appendLSLog(tailString(out, 2500))
		}

		if !d.isLiteSpeedInstalled() {
			d.appendLSLog("KURULUM HATASI: LiteSpeed ikili dosyasi (/usr/local/lsws/bin/lshttpd) bulunamadi.")
			return
		}

		d.appendLSLog("=== [4/4] VeloPanel Apache-uyumlu vhost entegrasyonu ve UFW ayarlaniyor ===")
		if err := d.configureLiteSpeedIntegration(); err != nil {
			d.appendLSLog("Entegrasyon uyarisi: " + err.Error())
		}
		// Open HTTP/3 QUIC (443/udp) and WebAdmin (7080/tcp)
		_, _ = runCmd(10*time.Second, "ufw", "allow", "443/udp")
		_, _ = runCmd(10*time.Second, "ufw", "allow", "7080/tcp")

		// Keep Nginx active until the user explicitly switches web engine
		if d.GetActiveEngine() == "nginx" {
			_, _ = runCmd(15*time.Second, "systemctl", "stop", "lsws")
			_, _ = runCmd(10*time.Second, lswsCtrl, "stop")
		}

		d.appendLSLog("=== LiteSpeed Enterprise kurulumu tamamlandi! Simdi 'LiteSpeed Enterprise' motoruna gecis yapabilirsiniz. ===")
	}()

	return nil
}

func shellSafe(s string) string {
	return regexp.MustCompile(`[^A-Za-z0-9\-_]`).ReplaceAllString(s, "")
}

func tailString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "...\n" + s[len(s)-max:]
}

func runBashWithLog(timeout time.Duration, script string) (string, error) {
	cmd := exec.Command("bash", "-c", script)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return out.String(), err
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		return out.String(), errors.New("islem zaman asimina ugradi")
	}
}

func (d *LinuxDriver) configureLiteSpeedIntegration() error {
	if err := os.MkdirAll(lswsSitesDir, 0755); err != nil {
		return err
	}
	_ = os.MkdirAll("/var/log/lsws", 0755)
	_ = os.MkdirAll("/var/cache/lsws", 0755)
	_, _ = runCmd(10*time.Second, "chown", "-R", "www-data:www-data", "/var/cache/lsws")

	if err := os.WriteFile(lswsMasterConf, []byte(RenderLiteSpeedMasterConfig(lswsSitesDir)), 0644); err != nil {
		return err
	}

	// Enable LiteSpeed WebAdmin Console (:7080) — required since LSWS 6.3.x
	enableAdminPath := "/usr/local/lsws/admin/conf/enable_webadmin"
	if _, err := os.Stat(enableAdminPath); os.IsNotExist(err) {
		_ = os.WriteFile(enableAdminPath, []byte("# Enabled by VeloPanel\n"), 0644)
		_, _ = runCmd(5*time.Second, "chown", "lsadm:lsadm", enableAdminPath)
	}

	// Wire LSWS httpd_config.xml to load VeloPanel's Apache-compatible vhost master config
	xmlPath := filepath.Join(lswsConfDir, "httpd_config.xml")
	b, err := os.ReadFile(xmlPath)
	if err != nil {
		return nil
	}
	content := string(b)
	upsertXMLTag := func(xmlStr, tag, val string) string {
		re := regexp.MustCompile(fmt.Sprintf(`<%s>[^<]*</%s>`, tag, tag))
		replacement := fmt.Sprintf("<%s>%s</%s>", tag, val, tag)
		if re.MatchString(xmlStr) {
			return re.ReplaceAllString(xmlStr, replacement)
		}
		anchor := "<loadApacheConf>"
		if idx := strings.Index(xmlStr, anchor); idx != -1 {
			endIdx := strings.Index(xmlStr[idx:], "\n")
			if endIdx != -1 {
				pos := idx + endIdx + 1
				return xmlStr[:pos] + "    " + replacement + "\n" + xmlStr[pos:]
			}
		}
		return strings.Replace(xmlStr, "<httpServerConfig>", "<httpServerConfig>\n    "+replacement, 1)
	}
	content = upsertXMLTag(content, "loadApacheConf", "1")
	content = upsertXMLTag(content, "apacheConfFile", lswsMasterConf)
	content = upsertXMLTag(content, "apachePortOffset", "0")
	content = upsertXMLTag(content, "autoReloadApacheConf", "1")
	if err := os.WriteFile(xmlPath, []byte(content), 0600); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "lsadm:lsadm", xmlPath)
	return nil
}

func (d *LinuxDriver) ApplyLiteSpeedLicense(serial string) (string, error) {
	if !d.isLiteSpeedInstalled() {
		return "", errors.New("LiteSpeed Enterprise henuz kurulu degil")
	}
	if err := ValidateLiteSpeedSerial(serial); err != nil {
		return "", err
	}
	serial = strings.TrimSpace(serial)

	serialFile := filepath.Join(lswsConfDir, "serial.no")
	licFile := filepath.Join(lswsConfDir, "license.key")
	trialFile := filepath.Join(lswsConfDir, "trial.key")
	_ = os.Rename(serialFile, serialFile+".bak")
	_ = os.Rename(licFile, licFile+".bak")
	_ = os.Rename(trialFile, trialFile+".bak")

	if err := os.WriteFile(serialFile, []byte(serial+"\n"), 0600); err != nil {
		return "", err
	}

	var out string
	var err error
	if strings.EqualFold(serial, "TRIAL") {
		out, err = runCmd(30*time.Second, lswsBin, "-t")
	} else {
		out, err = runCmd(30*time.Second, lswsBin, "-r")
	}
	if err != nil {
		return out, fmt.Errorf("Lisans kaydi basarisiz: %s", out)
	}
	if d.isLiteSpeedActive() {
		_, _ = runCmd(15*time.Second, lswsCtrl, "restart")
	}
	return out, nil
}

func (d *LinuxDriver) VerifyLiteSpeedLicense() (string, error) {
	if !d.isLiteSpeedInstalled() {
		return "", errors.New("LiteSpeed Enterprise henuz kurulu degil")
	}
	out, err := runCmd(30*time.Second, lswsBin, "-V")
	if err != nil {
		return out, fmt.Errorf("Lisans dogrulama hatasi: %s", out)
	}
	return out, nil
}

func (d *LinuxDriver) MigrateLiteSpeedLicense() (string, error) {
	if !d.isLiteSpeedInstalled() {
		return "", errors.New("LiteSpeed Enterprise henuz kurulu degil")
	}
	out, err := runCmd(30*time.Second, lswsBin, "-m")
	if err != nil {
		return out, fmt.Errorf("Lisans tasima hatasi: %s", out)
	}
	return out, nil
}

func (d *LinuxDriver) ControlLiteSpeed(action string) error {
	if !d.isLiteSpeedInstalled() {
		return errors.New("LiteSpeed Enterprise henuz kurulu degil")
	}
	switch action {
	case "start", "stop", "restart", "reload":
		_, err := runCmd(25*time.Second, lswsCtrl, action)
		return err
	default:
		return fmt.Errorf("gecersiz servis islemi: %s", action)
	}
}

func (d *LinuxDriver) lswsSitePath(domain string) string {
	return filepath.Join(lswsSitesDir, domain+".conf")
}

func (d *LinuxDriver) writeLiteSpeedVHost(site *store.Site, reload bool) error {
	if err := os.MkdirAll(lswsSitesDir, 0755); err != nil {
		return err
	}
	if _, err := os.Stat(lswsMasterConf); os.IsNotExist(err) {
		_ = os.WriteFile(lswsMasterConf, []byte(RenderLiteSpeedMasterConfig(lswsSitesDir)), 0644)
	}
	cfg := RenderLiteSpeedVHost(site)
	if err := os.WriteFile(d.lswsSitePath(site.Domain), []byte(cfg), 0644); err != nil {
		return err
	}
	if reload && d.isLiteSpeedActive() {
		_, err := runCmd(20*time.Second, lswsCtrl, "reload")
		return err
	}
	return nil
}

func (d *LinuxDriver) GetLiteSpeedVHostConfig(domain string) (string, error) {
	if err := ValidateDomain(domain); err != nil {
		return "", err
	}
	b, err := os.ReadFile(d.lswsSitePath(domain))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (d *LinuxDriver) SaveLiteSpeedVHostConfig(domain, content string) error {
	if err := ValidateDomain(domain); err != nil {
		return err
	}
	if err := os.MkdirAll(lswsSitesDir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(d.lswsSitePath(domain), []byte(content), 0644); err != nil {
		return err
	}
	if d.isLiteSpeedActive() {
		_, err := runCmd(20*time.Second, lswsCtrl, "reload")
		return err
	}
	return nil
}

func (d *LinuxDriver) stopAllWebEngines() {
	_, _ = runCmd(15*time.Second, "systemctl", "stop", "nginx")
	_, _ = runCmd(10*time.Second, "systemctl", "disable", "nginx")
	_, _ = runCmd(15*time.Second, "systemctl", "stop", "lshttpd")
	_, _ = runCmd(10*time.Second, "systemctl", "disable", "lshttpd")
	_, _ = runCmd(10*time.Second, lswsCtrl, "stop")
	_, _ = runCmd(15*time.Second, "systemctl", "stop", "openlitespeed")
	_, _ = runCmd(10*time.Second, "systemctl", "disable", "openlitespeed")
	_, _ = runCmd(10*time.Second, olsCtrl, "stop")
	time.Sleep(500 * time.Millisecond)
}

func (d *LinuxDriver) SwitchWebEngine(engine string, sites []store.Site) error {
	switch engine {
	case "litespeed":
		if !d.isLiteSpeedInstalled() {
			return errors.New("Once LiteSpeed Enterprise kurulumunu tamamlayin")
		}
		_ = d.ensureDefaultVHostAssets()
		if err := d.configureLiteSpeedIntegration(); err != nil {
			return err
		}
		_ = os.WriteFile(lswsMasterConf, []byte(RenderLiteSpeedMasterConfig(lswsSitesDir)), 0644)
		for i := range sites {
			if err := d.writeLiteSpeedVHost(&sites[i], false); err != nil {
				return err
			}
		}
		if hCfg := d.getHostnameConfig(); hCfg.Domain != "" {
			_ = os.WriteFile(hostnameLSWSConf, []byte(RenderLiteSpeedHostnameConfig(hCfg)), 0644)
		}
		d.stopAllWebEngines()
		if _, err := runCmd(25*time.Second, "systemctl", "enable", "--now", "lshttpd"); err != nil {
			if _, err2 := runCmd(25*time.Second, lswsCtrl, "start"); err2 != nil {
				_, _ = runCmd(20*time.Second, "systemctl", "enable", "--now", "nginx")
				return fmt.Errorf("LiteSpeed Enterprise baslatilamadi (Nginx geri acildi): %w", err2)
			}
		}
		d.SetActiveEngine("litespeed")
		return nil

	case "openlitespeed":
		if !d.isOpenLiteSpeedInstalled() {
			return errors.New("Once OpenLiteSpeed kurulumunu tamamlayin")
		}
		if err := d.SyncOpenLiteSpeedSites(sites, false); err != nil {
			return err
		}
		d.stopAllWebEngines()
		if _, err := runCmd(25*time.Second, "systemctl", "enable", "--now", "openlitespeed"); err != nil {
			if _, err2 := runCmd(25*time.Second, olsCtrl, "start"); err2 != nil {
				_, _ = runCmd(20*time.Second, "systemctl", "enable", "--now", "nginx")
				return fmt.Errorf("OpenLiteSpeed baslatilamadi (Nginx geri acildi): %w", err2)
			}
		}
		d.SetActiveEngine("openlitespeed")
		return nil

	case "nginx":
		_ = d.ensureDefaultVHostAssets()
		_ = os.WriteFile(defaultNginxAvailPath, []byte(RenderNginxDefaultVHost()), 0644)
		if _, err := os.Lstat(defaultNginxEnabPath); os.IsNotExist(err) {
			_ = os.Symlink(defaultNginxAvailPath, defaultNginxEnabPath)
		}
		_ = os.Remove("/etc/nginx/sites-enabled/default")
		for i := range sites {
			cfg := RenderNginxConfig(&sites[i])
			_ = os.WriteFile(d.nginxAvailPath(sites[i].Domain), []byte(cfg), 0644)
			enabled := d.nginxEnabledPath(sites[i].Domain)
			if _, err := os.Lstat(enabled); os.IsNotExist(err) {
				_ = os.Symlink(d.nginxAvailPath(sites[i].Domain), enabled)
			}
		}
		if hCfg := d.getHostnameConfig(); hCfg.Domain != "" {
			_ = os.WriteFile(hostnameNginxAvail, []byte(RenderNginxHostnameConfig(hCfg)), 0644)
			if _, err := os.Lstat(hostnameNginxEnab); os.IsNotExist(err) {
				_ = os.Symlink(hostnameNginxAvail, hostnameNginxEnab)
			}
		}
		if _, err := runCmd(15*time.Second, "nginx", "-t"); err != nil {
			return fmt.Errorf("Nginx yapilandirma dogrulamasi basarisiz: %w", err)
		}
		d.stopAllWebEngines()
		if _, err := runCmd(20*time.Second, "systemctl", "enable", "--now", "nginx"); err != nil {
			return err
		}
		d.SetActiveEngine("nginx")
		return nil

	default:
		return fmt.Errorf("desteklenmeyen web motoru: %s", engine)
	}
}
