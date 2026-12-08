package driver

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const deployHookPath = "/etc/letsencrypt/renewal-hooks/deploy/velopanel-reload.sh"

// EnsureAutoSSLSystemHook installs the Certbot deploy hook so renewed certs always reload
// whichever web server (LiteSpeed Enterprise or Nginx) is currently active, and enables certbot.timer.
func (d *LinuxDriver) EnsureAutoSSLSystemHook() error {
	_ = os.MkdirAll("/etc/letsencrypt/renewal-hooks/deploy", 0755)
	hook := `#!/usr/bin/env bash
# Managed by VeloPanel AutoSSL — reloads active web server after certificate renewal
if [ -f /tmp/lshttpd/lshttpd.pid ]; then
  PID=$(cat /tmp/lshttpd/lshttpd.pid 2>/dev/null || true)
  EXE=$(readlink "/proc/${PID}/exe" 2>/dev/null || true)
  if [[ "$EXE" == /usr/local/ols/* ]]; then
    /usr/local/ols/bin/lswsctrl reload >/dev/null 2>&1 || true
  elif [[ "$EXE" == /usr/local/lsws/* ]]; then
    /usr/local/lsws/bin/lswsctrl reload >/dev/null 2>&1 || true
  fi
fi
if systemctl is-active --quiet nginx; then
  nginx -t >/dev/null 2>&1 && systemctl reload nginx >/dev/null 2>&1 || true
fi
# Refresh Pure-FTPd TLS certificate if renewed cert matches current hostname
CUR_HOST=$(hostname -f 2>/dev/null || hostname 2>/dev/null || true)
if [ -n "$CUR_HOST" ] && [ -f "/etc/letsencrypt/live/${CUR_HOST}/privkey.pem" ] && [ -f "/etc/letsencrypt/live/${CUR_HOST}/fullchain.pem" ]; then
  cat "/etc/letsencrypt/live/${CUR_HOST}/privkey.pem" "/etc/letsencrypt/live/${CUR_HOST}/fullchain.pem" > /etc/ssl/private/pure-ftpd.pem 2>/dev/null || true
  chmod 600 /etc/ssl/private/pure-ftpd.pem 2>/dev/null || true
  systemctl reload-or-restart pure-ftpd >/dev/null 2>&1 || true
fi
`
	if err := os.WriteFile(deployHookPath, []byte(hook), 0755); err != nil {
		return err
	}
	_, _ = runCmd(10*time.Second, "systemctl", "enable", "--now", "certbot.timer")
	return nil
}

// RenewAllSSL executes certbot renew for all certificates and reloads the active web server.
func (d *LinuxDriver) RenewAllSSL() (string, error) {
	out, err := runCmd(3*time.Minute, "certbot", "renew", "--non-interactive", "--deploy-hook", deployHookPath)
	if err != nil {
		return out, fmt.Errorf("certbot renew hatasi: %w", err)
	}
	switch d.GetActiveEngine() {
	case "litespeed":
		_ = d.ControlLiteSpeed("reload")
	case "openlitespeed":
		_ = d.ControlOpenLiteSpeed("reload")
	default:
		_, _ = runCmd(15*time.Second, "systemctl", "reload", "nginx")
	}
	return out, nil
}

func (d *LinuxDriver) GetServerPublicIP() string {
	if out, err := runCmd(3*time.Second, "hostname", "-I"); err == nil {
		fields := strings.Fields(out)
		if len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}
