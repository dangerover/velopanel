package driver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	WebmailInstallDir = "/usr/share/velopanel-webmail"
	WebmailPort       = 8082
	AdminerInstallDir = "/usr/share/velopanel-adminer"
	AdminerPort       = 8083
)

func detectFastCGISocket() string {
	for _, v := range []string{"8.3", "8.4", "8.5", "8.6", "8.2", "8.1", "7.4"} {
		sock := fmt.Sprintf("/run/php/php%s-fpm.sock", v)
		if _, err := os.Stat(sock); err == nil {
			return sock
		}
	}
	return "/run/php/php8.3-fpm.sock"
}

func writeNginxWebAppVHost(confName, docRoot string, port int) error {
	if _, err := os.Stat("/etc/nginx/sites-available"); err != nil {
		return nil
	}
	sock := detectFastCGISocket()
	cfg := fmt.Sprintf(`# Managed by VeloPanel — Built-in Web App (%s on :%d)
server {
    listen %d;
    listen [::]:%d;
    server_name _;

    root %s;
    index index.php index.html;
    client_max_body_size 128M;

    add_header X-Content-Type-Options "nosniff" always;
    add_header X-Frame-Options "SAMEORIGIN" always;

    location ~ ^/data/ {
        deny all;
    }

    location / {
        try_files $uri $uri/ /index.php?$query_string;
    }

    location ~ \.php$ {
        try_files $uri =404;
        include fastcgi_params;
        fastcgi_index index.php;
        fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;
        fastcgi_pass unix:%s;
        fastcgi_read_timeout 300;
    }
}
`, confName, port, port, port, docRoot, sock)

	avail := filepath.Join("/etc/nginx/sites-available", confName+".conf")
	enab := filepath.Join("/etc/nginx/sites-enabled", confName+".conf")
	if err := os.WriteFile(avail, []byte(cfg), 0644); err != nil {
		return err
	}
	_ = os.Remove(enab)
	_ = os.Symlink(avail, enab)
	return nil
}

func (d *LinuxDriver) reloadWebForApp() {
	if d.isLiteSpeedInstalled() {
		_ = os.MkdirAll(lswsSitesDir, 0755)
		_ = os.WriteFile(lswsMasterConf, []byte(RenderLiteSpeedMasterConfig(lswsSitesDir)), 0644)
	}
	eng := d.GetActiveEngine()
	switch eng {
	case "nginx":
		if _, err := runCmd(15*time.Second, "nginx", "-t"); err == nil {
			_, _ = runCmd(15*time.Second, "systemctl", "reload", "nginx")
		}
	case "openlitespeed":
		if _, err := os.Stat(olsCtrl); err == nil {
			_, _ = runCmd(20*time.Second, olsCtrl, "reload")
		} else {
			_, _ = runCmd(15*time.Second, "systemctl", "reload", "openlitespeed")
		}
	case "litespeed":
		if _, err := os.Stat(lswsCtrl); err == nil {
			_, _ = runCmd(20*time.Second, lswsCtrl, "reload")
		}
	}
}

func (d *LinuxDriver) GetWebmailStatus() (*WebAppStatus, error) {
	d.mu.RLock()
	running := d.webmailInstallRunning
	logTxt := d.webmailInstallLog.String()
	d.mu.RUnlock()

	st := &WebAppStatus{
		Name:           "SnappyMail Webmail",
		Port:           WebmailPort,
		InstallDir:     WebmailInstallDir,
		InstallRunning: running,
		InstallLog:     logTxt,
	}
	if _, err := os.Stat(filepath.Join(WebmailInstallDir, "index.php")); err == nil {
		st.Installed = true
		if b, err := os.ReadFile(filepath.Join(WebmailInstallDir, "data", "VERSION")); err == nil {
			st.Version = strings.TrimSpace(string(b))
		}
		if st.Version == "" {
			if entries, err := os.ReadDir(filepath.Join(WebmailInstallDir, "snappymail", "v")); err == nil && len(entries) > 0 {
				st.Version = entries[0].Name()
			}
		}
	}
	return st, nil
}

func (d *LinuxDriver) appendWebmailLog(s string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.webmailInstallLog.WriteString(s)
	if !strings.HasSuffix(s, "\n") {
		d.webmailInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) InstallWebmail() error {
	d.mu.Lock()
	if d.webmailInstallRunning {
		d.mu.Unlock()
		return errors.New("Webmail kurulumu zaten devam ediyor")
	}
	d.webmailInstallRunning = true
	d.webmailInstallLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.webmailInstallRunning = false
			d.mu.Unlock()
		}()
		d.appendWebmailLog("=== VeloPanel Webmail (SnappyMail) Kurulumu Baslatildi ===")
		script := fmt.Sprintf(`set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
mkdir -p %s
TMP_ZIP="/tmp/snappymail-latest.zip"
rm -f "$TMP_ZIP"

# Fetch latest SnappyMail release URL from GitHub API (fallback to official repository)
DL_URL=$(curl -fsSL https://api.github.com/repos/the-djmaze/snappymail/releases/latest 2>/dev/null | grep -oE 'https://github\.com/the-djmaze/snappymail/releases/download/[^"]+\.zip' | grep -v 'owncloud\|nextcloud' | head -n 1 || true)
if [ -z "$DL_URL" ]; then
  DL_URL="https://snappymail.eu/repository/latest.tar.gz"
  echo "Downloading SnappyMail tarball: $DL_URL"
  curl -fsSL -o /tmp/snappymail-latest.tar.gz "$DL_URL"
  tar -xzf /tmp/snappymail-latest.tar.gz -C %s
  rm -f /tmp/snappymail-latest.tar.gz
else
  echo "Downloading SnappyMail release: $DL_URL"
  curl -fsSL -o "$TMP_ZIP" "$DL_URL"
  command -v unzip >/dev/null 2>&1 || apt-get install -y unzip
  unzip -qo "$TMP_ZIP" -d %s
  rm -f "$TMP_ZIP"
fi

# Pre-configure default wildcard domain for local Postfix + Dovecot
DOM_DIR="%s/data/_data_/_default_/domains"
mkdir -p "$DOM_DIR"
cat >"$DOM_DIR/default.json" <<'DOMJSON'
{
    "IMAP": {
        "host": "127.0.0.1",
        "port": 143,
        "type": 0,
        "timeout": 300,
        "shortLogin": false,
        "lowerLogin": true,
        "sasl": [
            "PLAIN",
            "LOGIN"
        ],
        "ssl": {
            "verify_peer": false,
            "verify_peer_name": false,
            "allow_self_signed": true
        }
    },
    "SMTP": {
        "host": "127.0.0.1",
        "port": 587,
        "type": 2,
        "timeout": 60,
        "shortLogin": false,
        "lowerLogin": true,
        "useAuth": true,
        "setSender": false,
        "usePhpMail": false,
        "ssl": {
            "verify_peer": false,
            "verify_peer_name": false,
            "allow_self_signed": true
        }
    }
}
DOMJSON
cp -f "$DOM_DIR/default.json" "$DOM_DIR/*.json"

chown -R www-data:www-data %s
find %s -type d -exec chmod 755 {} \;
find %s -type f -exec chmod 644 {} \;
chmod -R 750 %s/data

ufw allow %d/tcp >/dev/null 2>&1 || true
echo "SnappyMail installed into %s on port %d!"
`, WebmailInstallDir, WebmailInstallDir, WebmailInstallDir, WebmailInstallDir, WebmailInstallDir, WebmailInstallDir, WebmailInstallDir, WebmailInstallDir, WebmailPort, WebmailInstallDir, WebmailPort)

		out, err := runBashWithLog(5*time.Minute, script)
		d.appendWebmailLog(tailString(out, 3000))
		if err != nil {
			d.appendWebmailLog("HATA: " + err.Error())
			return
		}
		if err := writeNginxWebAppVHost("velopanel-webmail", WebmailInstallDir, WebmailPort); err != nil {
			d.appendWebmailLog("Nginx vhost uyarisi: " + err.Error())
		}
		d.reloadWebForApp()
		d.appendWebmailLog("=== SnappyMail Webmail hazir! (Port :8082) ===")
	}()
	return nil
}

func (d *LinuxDriver) GetAdminerStatus() (*WebAppStatus, error) {
	d.mu.RLock()
	running := d.adminerInstallRunning
	logTxt := d.adminerInstallLog.String()
	d.mu.RUnlock()

	st := &WebAppStatus{
		Name:           "Adminer (PostgreSQL & MySQL)",
		Port:           AdminerPort,
		InstallDir:     AdminerInstallDir,
		InstallRunning: running,
		InstallLog:     logTxt,
	}
	idxPath := filepath.Join(AdminerInstallDir, "index.php")
	if b, err := os.ReadFile(idxPath); err == nil && len(b) > 1000 {
		st.Installed = true
		head := string(b)
		if len(head) > 4000 {
			head = head[:4000]
		}
		if idx := strings.Index(head, "@version "); idx >= 0 {
			rest := head[idx+9:]
			if nl := strings.IndexAny(rest, "\r\n "); nl > 0 {
				st.Version = strings.TrimSpace(rest[:nl])
			}
		}
		if st.Version == "" {
			st.Version = "latest"
		}
	}
	return st, nil
}

func (d *LinuxDriver) appendAdminerLog(s string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.adminerInstallLog.WriteString(s)
	if !strings.HasSuffix(s, "\n") {
		d.adminerInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) InstallAdminer() error {
	d.mu.Lock()
	if d.adminerInstallRunning {
		d.mu.Unlock()
		return errors.New("Adminer kurulumu zaten devam ediyor")
	}
	d.adminerInstallRunning = true
	d.adminerInstallLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.adminerInstallRunning = false
			d.mu.Unlock()
		}()
		d.appendAdminerLog("=== Adminer (PostgreSQL & MySQL Web Arayuzu) Kuruluyor ===")
		script := fmt.Sprintf(`set -euo pipefail
mkdir -p %s
TMP_PHP="/tmp/adminer-latest.php"
rm -f "$TMP_PHP"

DL_URL=$(curl -fsSL https://api.github.com/repos/vrana/adminer/releases/latest 2>/dev/null | grep -oE 'https://github\.com/vrana/adminer/releases/download/[^"]+/adminer-[0-9.]+\.php' | head -n 1 || true)
if [ -z "$DL_URL" ]; then
  DL_URL="https://www.adminer.org/latest.php"
fi
echo "Downloading Adminer: $DL_URL"
curl -fsSL -L -o "$TMP_PHP" "$DL_URL"
head -c 5 "$TMP_PHP" | grep -q '<?php'
mv -f "$TMP_PHP" %s/index.php
chown -R www-data:www-data %s
chmod 755 %s
chmod 644 %s/index.php

ufw allow %d/tcp >/dev/null 2>&1 || true
echo "Adminer installed into %s on port %d!"
`, AdminerInstallDir, AdminerInstallDir, AdminerInstallDir, AdminerInstallDir, AdminerInstallDir, AdminerPort, AdminerInstallDir, AdminerPort)

		out, err := runBashWithLog(3*time.Minute, script)
		d.appendAdminerLog(tailString(out, 2000))
		if err != nil {
			d.appendAdminerLog("HATA: " + err.Error())
			return
		}
		if err := writeNginxWebAppVHost("velopanel-adminer", AdminerInstallDir, AdminerPort); err != nil {
			d.appendAdminerLog("Nginx vhost uyarisi: " + err.Error())
		}
		d.reloadWebForApp()
		d.appendAdminerLog("=== Adminer hazir! (Port :8083) ===")
	}()
	return nil
}
