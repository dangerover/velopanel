package driver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"velopanel/internal/store"
)

const (
	olsRoot       = "/usr/local/ols"
	olsBin        = "/usr/local/ols/bin/openlitespeed"
	olsCtrl       = "/usr/local/ols/bin/lswsctrl"
	olsMasterConf = "/usr/local/ols/conf/httpd_config.conf"
	olsVHostsDir  = "/usr/local/ols/conf/vhosts"
)

func (d *LinuxDriver) isOpenLiteSpeedInstalled() bool {
	_, err := os.Stat(olsBin)
	return err == nil
}

func readLSHTTPDExePath() string {
	b, err := os.ReadFile("/tmp/lshttpd/lshttpd.pid")
	if err != nil {
		return ""
	}
	pid := strings.TrimSpace(string(b))
	if pid == "" {
		return ""
	}
	exe, err := os.Readlink("/proc/" + pid + "/exe")
	if err != nil {
		return ""
	}
	return exe
}

func (d *LinuxDriver) isOpenLiteSpeedActive() bool {
	if !d.isOpenLiteSpeedInstalled() {
		return false
	}
	exe := readLSHTTPDExePath()
	return strings.HasPrefix(exe, "/usr/local/ols/")
}

func (d *LinuxDriver) GetOpenLiteSpeedStatus() (*OpenLiteSpeedStatus, error) {
	d.mu.RLock()
	installRunning := d.olsInstallRunning
	installLog := d.olsInstallLog.String()
	engine := d.activeEngine
	if engine == "" {
		engine = "nginx"
	}
	d.mu.RUnlock()

	st := &OpenLiteSpeedStatus{
		Installed:      d.isOpenLiteSpeedInstalled(),
		Active:         d.isOpenLiteSpeedActive(),
		WebEngine:      engine,
		WebAdminPort:   7081,
		QUICEnabled:    true,
		LSPHPVersions:  d.detectLSPHPVersions(),
		InstallRunning: installRunning,
		InstallLog:     installLog,
	}

	if st.Installed {
		if out, err := runCmd(4*time.Second, olsBin, "-v"); err == nil {
			st.Version = strings.TrimSpace(strings.Split(out, "\n")[0])
		}
	}
	return st, nil
}

func (d *LinuxDriver) appendOLSLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.olsInstallLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.olsInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) InstallOpenLiteSpeed(adminPass string, installLSPHP bool) error {
	if len(strings.TrimSpace(adminPass)) < 6 {
		return errors.New("WebAdmin sifresi en az 6 karakter olmalidir")
	}

	d.mu.Lock()
	if d.olsInstallRunning {
		d.mu.Unlock()
		return errors.New("OpenLiteSpeed kurulumu zaten devam ediyor")
	}
	d.olsInstallRunning = true
	d.olsInstallLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.olsInstallRunning = false
			d.mu.Unlock()
		}()

		d.appendOLSLog("=== [1/3] OpenLiteSpeed (izole /usr/local/ols) kurulumu baslatiliyor ===")
		if installLSPHP {
			repoScript := `export DEBIAN_FRONTEND=noninteractive
if [ ! -f /etc/apt/sources.list.d/lst_debian_repo.list ]; then
  wget -qO - https://rpms.litespeedtech.com/debian/enable_lst_debian_repo.sh | bash
fi
apt-get update -y
for v in 81 82 83 84 85 86; do
  if apt-cache show lsphp${v} >/dev/null 2>&1; then
    apt-get install -y lsphp${v} lsphp${v}-common lsphp${v}-mysql lsphp${v}-curl lsphp${v}-intl || true
    apt-get install -y lsphp${v}-opcache lsphp${v}-imagick || true
  fi
done`
			if out, err := runBashWithLog(8*time.Minute, repoScript); err != nil {
				d.appendOLSLog("LSPHP uyarisi: " + err.Error())
			} else {
				d.appendOLSLog(tailString(out, 2000))
			}
		}

		d.appendOLSLog("=== [2/3] Resmi OpenLiteSpeed paketi indiriliyor ve /usr/local/ols altina kuruluyor ===")
		script := fmt.Sprintf(`set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
WORK="/tmp/ols-install"
rm -rf "$WORK"
mkdir -p "$WORK"
cd "$WORK"
if [ ! -f /etc/apt/sources.list.d/lst_debian_repo.list ]; then
  wget -qO - https://rpms.litespeedtech.com/debian/enable_lst_debian_repo.sh | bash
  apt-get update -y
fi
apt-get download openlitespeed
dpkg-deb -x openlitespeed_*.deb "$WORK/root"
rm -rf /usr/local/ols
mv "$WORK/root/usr/local/lsws" /usr/local/ols
rm -rf "$WORK"

mkdir -p /usr/local/ols/conf/vhosts /usr/local/ols/logs /var/log/ols /var/cache/ols /usr/local/ols/admin/conf/cert
chown -R www-data:www-data /var/log/ols /var/cache/ols /usr/local/ols/logs
sed -i 's|/usr/local/lsws|/usr/local/ols|g' /usr/local/ols/bin/lswsctrl || true
sed -i 's|/usr/local/lsws|/usr/local/ols|g' /usr/local/ols/admin/misc/admpass.sh || true

HASH=$(php -r 'echo password_hash($argv[1], PASSWORD_BCRYPT);' -- %q 2>/dev/null || openssl passwd -6 %q)
printf 'admin:%%s\n' "$HASH" > /usr/local/ols/admin/conf/htpasswd
PUBLIC_IP=$(hostname -I | awk '{print $1}')
openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
  -keyout /usr/local/ols/admin/conf/cert/admin.key \
  -out /usr/local/ols/admin/conf/cert/admin.crt \
  -subj "/CN=${PUBLIC_IP}/O=VeloPanel-OLS/C=TR" 2>/dev/null

cat >/usr/local/ols/admin/conf/admin_config.conf <<'ADMINCFG'
enableCoreDump            0
sessionTimeout            3600
errorlog $SERVER_ROOT/admin/logs/error.log {
  useServer               0
  logLevel                INFO
  rollingSize             10M
}
accesslog $SERVER_ROOT/admin/logs/access.log {
  useServer               0
  rollingSize             10M
  keepDays                30
}
accessControl  {
  allow                   ALL
}
listener adminListener {
  address                 *:7081
  secure                  1
  keyFile                 $SERVER_ROOT/admin/conf/cert/admin.key
  certFile                $SERVER_ROOT/admin/conf/cert/admin.crt
}
ADMINCFG

touch /usr/local/ols/admin/conf/enable_webadmin
chown -R lsadm:lsadm /usr/local/ols/conf /usr/local/ols/admin/conf 2>/dev/null || true
chown root:www-data /usr/local/ols/admin/cgid 2>/dev/null || true
chmod 710 /usr/local/ols/admin/cgid 2>/dev/null || true
chmod 700 /usr/local/ols/admin/cgid/secret 2>/dev/null || true

cat >/etc/systemd/system/openlitespeed.service <<'UNIT'
[Unit]
Description=OpenLiteSpeed HTTP Server (VeloPanel Managed)
After=network.target

[Service]
Type=forking
PIDFile=/tmp/lshttpd/lshttpd.pid
ExecStart=/usr/local/ols/bin/lswsctrl start
ExecReload=/usr/local/ols/bin/lswsctrl reload
ExecStop=/usr/local/ols/bin/lswsctrl stop
Restart=on-failure

[Install]
WantedBy=multi-user.target
UNIT

systemctl daemon-reload
ufw allow 443/udp || true
ufw allow 7081/tcp || true
/usr/local/ols/bin/openlitespeed -v
`, adminPass, adminPass)

		if out, err := runBashWithLog(6*time.Minute, script); err != nil {
			d.appendOLSLog("KURULUM HATASI: " + err.Error())
			d.appendOLSLog(tailString(out, 2500))
			return
		} else {
			d.appendOLSLog(tailString(out, 2000))
		}
		d.appendOLSLog("=== [3/3] OpenLiteSpeed kurulumu tamamlandi! Simdi 'OpenLiteSpeed' motoruna gecis yapabilirsiniz. ===")
	}()

	return nil
}

func (d *LinuxDriver) ControlOpenLiteSpeed(action string) error {
	if !d.isOpenLiteSpeedInstalled() {
		return errors.New("OpenLiteSpeed henuz kurulu degil")
	}
	switch action {
	case "start", "stop", "restart", "reload":
		_, err := runCmd(25*time.Second, olsCtrl, action)
		return err
	default:
		return fmt.Errorf("gecersiz servis islemi: %s", action)
	}
}

func (d *LinuxDriver) olsSiteVHostPath(domain string) string {
	return filepath.Join(olsVHostsDir, domain, "vhconf.conf")
}

func (d *LinuxDriver) SyncOpenLiteSpeedSites(sites []store.Site, reload bool) error {
	if !d.isOpenLiteSpeedInstalled() {
		return nil
	}
	_ = os.MkdirAll("/var/log/ols", 0755)
	_ = os.MkdirAll("/var/cache/ols", 0755)
	_ = os.MkdirAll("/usr/local/ols/extapp-sock", 0755)
	_ = os.MkdirAll("/usr/local/ols/admin/cgid/secret", 0700)
	_ = os.WriteFile("/usr/local/ols/admin/conf/enable_webadmin", []byte(""), 0644)
	// Symlink installed LSPHP directories into /usr/local/ols so relative path lsphpXX/bin/lsphp & WebAdmin admin_php work
	for _, short := range []string{"74", "81", "82", "83", "84", "85", "86"} {
		src := fmt.Sprintf("/usr/local/lsws/lsphp%s", short)
		dst := fmt.Sprintf("/usr/local/ols/lsphp%s", short)
		if _, err := os.Stat(src); err == nil {
			_ = os.Remove(dst)
			_ = os.Symlink(src, dst)
		}
	}
	_, _ = runCmd(5*time.Second, "chown", "-R", "www-data:www-data", "/var/log/ols", "/var/cache/ols", "/usr/local/ols/extapp-sock")
	_, _ = runCmd(5*time.Second, "chown", "root:www-data", "/usr/local/ols/admin/cgid")
	_, _ = runCmd(5*time.Second, "chmod", "710", "/usr/local/ols/admin/cgid")
	_, _ = runCmd(5*time.Second, "chmod", "700", "/usr/local/ols/admin/cgid/secret")

	_ = d.ensureDefaultVHostAssets()

	// Write default catch-all vhost
	defDir := filepath.Join(olsVHostsDir, defaultOLSVHostName)
	_ = os.MkdirAll(defDir, 0755)
	_ = os.WriteFile(filepath.Join(defDir, "vhconf.conf"), []byte(RenderOLSDefaultVHostConfig()), 0644)

	// Write built-in phpMyAdmin (:8081), Webmail (:8082), and Adminer (:8083) vhosts
	for _, app := range []struct{ name, root string }{
		{"velopanel-pma", "/usr/share/velopanel-pma"},
		{"velopanel-webmail", WebmailInstallDir},
		{"velopanel-adminer", AdminerInstallDir},
	} {
		_ = os.MkdirAll(app.root, 0755)
		appDir := filepath.Join(olsVHostsDir, app.name)
		_ = os.MkdirAll(appDir, 0755)
		_ = os.WriteFile(filepath.Join(appDir, "vhconf.conf"), []byte(RenderOLSAppVHostConfig(app.root)), 0644)
	}

	// Write each site vhost
	for i := range sites {
		sDir := filepath.Join(olsVHostsDir, sites[i].Domain)
		_ = os.MkdirAll(sDir, 0755)
		if err := os.WriteFile(filepath.Join(sDir, "vhconf.conf"), []byte(RenderOLSVHostConfig(&sites[i])), 0644); err != nil {
			return err
		}
	}

	// Write hostname vhost if configured
	hCfg := d.getHostnameConfig()
	if hCfg.Domain != "" {
		hDir := filepath.Join(olsVHostsDir, hostnameOLSVHost)
		_ = os.MkdirAll(hDir, 0755)
		_ = os.WriteFile(filepath.Join(hDir, "vhconf.conf"), []byte(RenderOLSHostnameVHostConfig(hCfg)), 0644)
	} else {
		_ = os.RemoveAll(filepath.Join(olsVHostsDir, hostnameOLSVHost))
	}

	// Write master httpd_config.conf
	if err := os.WriteFile(olsMasterConf, []byte(RenderOLSMasterConfig(sites, hCfg)), 0644); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "-R", "lsadm:lsadm", "/usr/local/ols/conf")

	if reload && d.isOpenLiteSpeedActive() {
		_, err := runCmd(20*time.Second, olsCtrl, "reload")
		return err
	}
	return nil
}

func (d *LinuxDriver) writeSingleOLSVHost(site *store.Site, reload bool) error {
	sDir := filepath.Join(olsVHostsDir, site.Domain)
	if err := os.MkdirAll(sDir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(sDir, "vhconf.conf"), []byte(RenderOLSVHostConfig(site)), 0644); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "-R", "lsadm:lsadm", sDir)
	if reload && d.isOpenLiteSpeedActive() {
		_, err := runCmd(20*time.Second, olsCtrl, "reload")
		return err
	}
	return nil
}

func (d *LinuxDriver) GetOLSVHostConfig(domain string) (string, error) {
	if err := ValidateDomain(domain); err != nil {
		return "", err
	}
	b, err := os.ReadFile(d.olsSiteVHostPath(domain))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (d *LinuxDriver) SaveOLSVHostConfig(domain, content string) error {
	if err := ValidateDomain(domain); err != nil {
		return err
	}
	sDir := filepath.Join(olsVHostsDir, domain)
	_ = os.MkdirAll(sDir, 0755)
	if err := os.WriteFile(filepath.Join(sDir, "vhconf.conf"), []byte(content), 0644); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "-R", "lsadm:lsadm", sDir)
	if d.isOpenLiteSpeedActive() {
		_, err := runCmd(20*time.Second, olsCtrl, "reload")
		return err
	}
	return nil
}
