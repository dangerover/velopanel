package driver

import (
	"bytes"
	"os"
	"path/filepath"
	"time"

	"velopanel/internal/store"
)

const (
	defaultVHostRoot      = "/var/www/_velopanel_default"
	defaultSSLCertDir     = "/etc/velopanel/ssl"
	defaultSSLCertPath    = "/etc/velopanel/ssl/default.crt"
	defaultSSLKeyPath     = "/etc/velopanel/ssl/default.key"
	defaultNginxAvailPath = "/etc/nginx/sites-available/00-velopanel-default.conf"
	defaultNginxEnabPath  = "/etc/nginx/sites-enabled/00-velopanel-default.conf"
	defaultOLSVHostName   = "_velopanel-default"
)

const defaultLandingHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>VeloPanel Server</title>
  <style>
    body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#090d16;color:#e2e8f0;font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;padding:24px}
    .card{max-width:480px;width:100%;background:#0f1623;border:1px solid #1e2b45;border-radius:16px;padding:32px;text-align:center;box-shadow:0 20px 50px rgba(0,0,0,.4)}
    .badge{display:inline-block;padding:4px 12px;border-radius:999px;background:rgba(16,185,129,.12);border:1px solid rgba(16,185,129,.3);color:#34d399;font-size:12px;font-weight:600;margin-bottom:14px}
    h1{margin:0 0 10px;font-size:20px;color:#fff}
    p{margin:0;font-size:14px;line-height:1.6;color:#94a3b8}
  </style>
</head>
<body>
  <div class="card">
    <div class="badge">VeloPanel</div>
    <h1>No Website Configured</h1>
    <p>This IP address or hostname is not mapped to any hosted website on this server.</p>
  </div>
</body>
</html>
`

// ensureDefaultVHostAssets prepares the fallback landing page and self-signed TLS certificate
// used by the default catch-all virtual host across LiteSpeed Enterprise, OpenLiteSpeed, and Nginx.
func (d *LinuxDriver) ensureDefaultVHostAssets() error {
	if err := os.MkdirAll(defaultVHostRoot, 0755); err != nil {
		return err
	}
	indexPath := filepath.Join(defaultVHostRoot, "index.html")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		_ = os.WriteFile(indexPath, []byte(defaultLandingHTML), 0644)
	}
	_, _ = runCmd(5*time.Second, "chown", "-R", "www-data:www-data", defaultVHostRoot)

	if err := os.MkdirAll(defaultSSLCertDir, 0755); err != nil {
		return err
	}
	if _, err := os.Stat(defaultSSLCertPath); os.IsNotExist(err) {
		_, _ = runCmd(20*time.Second, "openssl", "req", "-x509", "-nodes", "-days", "3650",
			"-newkey", "rsa:2048",
			"-keyout", defaultSSLKeyPath,
			"-out", defaultSSLCertPath,
			"-subj", "/CN=localhost")
	}
	_ = os.Chmod(defaultSSLCertPath, 0644)
	_ = os.Chmod(defaultSSLKeyPath, 0640)
	_, _ = runCmd(5*time.Second, "chgrp", "www-data", defaultSSLKeyPath)
	return nil
}

// RenderNginxDefaultVHost renders a catch-all Nginx server block for ports 80 and 443
// so raw IP or unconfigured domain requests never fall through to a hosted customer site.
func RenderNginxDefaultVHost() string {
	return `# Managed by VeloPanel — Default catch-all server for raw IP / unconfigured domains
server {
    listen 80 default_server;
    listen [::]:80 default_server;
    server_name _;

    root /var/www/_velopanel_default;
    index index.html;

    location / {
        try_files $uri $uri/ /index.html;
    }
}

server {
    listen 443 ssl http2 default_server;
    listen [::]:443 ssl http2 default_server;
    server_name _;

    ssl_certificate /etc/velopanel/ssl/default.crt;
    ssl_certificate_key /etc/velopanel/ssl/default.key;
    ssl_protocols TLSv1.2 TLSv1.3;

    root /var/www/_velopanel_default;
    index index.html;

    location / {
        try_files $uri $uri/ /index.html;
    }
}
`
}

// RenderOLSDefaultVHostConfig builds /usr/local/ols/conf/vhosts/_velopanel-default/vhconf.conf.
func RenderOLSDefaultVHostConfig() string {
	return `# Managed by VeloPanel — OpenLiteSpeed default catch-all VHost
docRoot                   /var/www/_velopanel_default
vhDomain                  *
enableGzip                1

index  {
  useServer               0
  indexFiles              index.html
}

accessControl  {
  allow                   ALL
}

vhssl  {
  keyFile                 /etc/velopanel/ssl/default.key
  certFile                /etc/velopanel/ssl/default.crt
  certChain               1
  sslProtocol             24
  enableECDHE             1
}
`
}

// EnsureDefaultVHost ensures the catch-all default vhost is installed for all web engines
// and reloads the active web engine if its configuration changed.
func (d *LinuxDriver) EnsureDefaultVHost(sites []store.Site) error {
	if err := d.ensureDefaultVHostAssets(); err != nil {
		return err
	}

	// 1. Sync Nginx default catch-all vhost
	nginxChanged := false
	if _, err := os.Stat("/etc/nginx/sites-available"); err == nil {
		desired := []byte(RenderNginxDefaultVHost())
		if cur, err := os.ReadFile(defaultNginxAvailPath); err != nil || !bytes.Equal(cur, desired) {
			_ = os.WriteFile(defaultNginxAvailPath, desired, 0644)
			nginxChanged = true
		}
		if _, err := os.Lstat(defaultNginxEnabPath); os.IsNotExist(err) {
			_ = os.Symlink(defaultNginxAvailPath, defaultNginxEnabPath)
			nginxChanged = true
		}
		// Remove stock Ubuntu default site if present so default_server does not conflict
		if _, err := os.Lstat("/etc/nginx/sites-enabled/default"); err == nil {
			_ = os.Remove("/etc/nginx/sites-enabled/default")
			nginxChanged = true
		}
	}

	// 2. Sync LiteSpeed Enterprise master config (includes catch-all :80 & :443 VirtualHosts before site includes)
	lswsChanged := false
	if d.isLiteSpeedInstalled() {
		_ = os.MkdirAll(lswsSitesDir, 0755)
		desired := []byte(RenderLiteSpeedMasterConfig(lswsSitesDir))
		if cur, err := os.ReadFile(lswsMasterConf); err != nil || !bytes.Equal(cur, desired) {
			_ = os.WriteFile(lswsMasterConf, desired, 0644)
			lswsChanged = true
		}
	}

	// 3. Sync OpenLiteSpeed master & default vhost
	olsChanged := false
	if d.isOpenLiteSpeedInstalled() {
		defPath := filepath.Join(olsVHostsDir, defaultOLSVHostName, "vhconf.conf")
		if _, err := os.Stat(defPath); os.IsNotExist(err) {
			olsChanged = true
		}
		_ = d.SyncOpenLiteSpeedSites(sites, false)
	}

	switch d.GetActiveEngine() {
	case "litespeed":
		if lswsChanged && d.isLiteSpeedActive() {
			_, err := runCmd(20*time.Second, lswsCtrl, "reload")
			return err
		}
	case "openlitespeed":
		if olsChanged && d.isOpenLiteSpeedActive() {
			_, err := runCmd(20*time.Second, olsCtrl, "reload")
			return err
		}
	default:
		if nginxChanged {
			if _, err := runCmd(15*time.Second, "nginx", "-t"); err == nil {
				_, _ = runCmd(15*time.Second, "systemctl", "reload", "nginx")
			}
		}
	}
	return nil
}
