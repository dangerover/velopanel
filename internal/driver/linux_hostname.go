package driver

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"velopanel/internal/config"
	"velopanel/internal/store"
)

const (
	hostnameWebRoot    = "/var/www/_velopanel_hostname"
	hostnameNginxAvail = "/etc/nginx/sites-available/_velopanel-hostname.conf"
	hostnameNginxEnab  = "/etc/nginx/sites-enabled/_velopanel-hostname.conf"
	hostnameLSWSConf   = "/etc/velopanel/litespeed/sites/_velopanel-hostname.conf"
	hostnameOLSVHost   = "_velopanel-hostname"
	pureFTPdCertPath   = "/etc/ssl/private/pure-ftpd.pem"
)

func (d *LinuxDriver) SetHostnameConfig(cfg store.HostnameConfig) {
	d.mu.Lock()
	d.hostnameCfg = cfg
	d.mu.Unlock()
}

func (d *LinuxDriver) getHostnameConfig() store.HostnameConfig {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.hostnameCfg
}

func (st *HostnameStatus) setPanelURLs() {
	ports := config.ListenersFromEnv().Ports()
	if st.ServerIP != "" {
		st.PanelHTTPURL = "http://" + net.JoinHostPort(st.ServerIP, fmt.Sprint(ports.Admin))
	}
	if st.Domain != "" {
		if st.SSLEnabled {
			st.PanelHTTPSURL = "https://" + st.Domain
			st.PanelDirectHTTPSURL = fmt.Sprintf("https://%s:%d", st.Domain, ports.AdminTLS)
		} else {
			st.PanelHTTPSURL = "http://" + st.Domain
		}
	}
}

func panelHTTPPort() int { return config.ListenersFromEnv().Ports().Admin }

func (d *LinuxDriver) GetHostnameStatus(cfg store.HostnameConfig) (*HostnameStatus, error) {
	sysHost, _ := os.Hostname()
	if out, err := runCmd(3*time.Second, "hostname", "-f"); err == nil && strings.TrimSpace(out) != "" {
		sysHost = strings.TrimSpace(out)
	}
	serverIP := d.GetServerPublicIP()

	resolvedIPs := make([]string, 0)
	dnsReady := false
	if cfg.Domain != "" {
		if ips, err := net.LookupIP(cfg.Domain); err == nil {
			for _, ip := range ips {
				s := ip.String()
				resolvedIPs = append(resolvedIPs, s)
				if serverIP != "" && s == serverIP {
					dnsReady = true
				}
			}
		}
		if cfg.SSLEnabled {
			if info, err := d.CheckSSLInfo(cfg.Domain); err == nil && info != nil {
				if !info.Enabled {
					cfg.SSLEnabled = false
				} else {
					if info.Issuer != "" {
						cfg.SSLIssuer = info.Issuer
					}
					if info.ExpiresAt != "" {
						cfg.SSLExpiresAt = info.ExpiresAt
					}
				}
			}
		}
	}

	st := &HostnameStatus{
		SystemHostname: sysHost,
		ServerIP:       serverIP,
		Domain:         cfg.Domain,
		DNSResolvedIPs: resolvedIPs,
		DNSReady:       dnsReady,
		SSLEnabled:     cfg.SSLEnabled,
		ForceHTTPS:     cfg.ForceHTTPS,
		SSLIssuer:      cfg.SSLIssuer,
		SSLExpiresAt:   cfg.SSLExpiresAt,
		Email:          cfg.Email,
		SyncPureFTPd:   cfg.SyncPureFTPd,
		ActiveEngine:   d.GetActiveEngine(),
		UpdatedAt:      cfg.UpdatedAt,
	}
	st.setPanelURLs()
	return st, nil
}

func (d *LinuxDriver) ConfigureHostname(cfg store.HostnameConfig, sites []store.Site) error {
	cfg.Domain = strings.ToLower(strings.TrimSpace(cfg.Domain))
	if cfg.Domain != "" {
		if err := ValidateDomain(cfg.Domain); err != nil {
			return err
		}
		// Prevent colliding with an existing hosted website domain
		for _, s := range sites {
			if strings.EqualFold(s.Domain, cfg.Domain) {
				return fmt.Errorf("hostname domain %q is already used as a hosted website; use a dedicated subdomain such as panel.%s or srv.%s", cfg.Domain, s.Domain, s.Domain)
			}
		}
		// Verify SSL cert actually exists if SSLEnabled is set
		if cfg.SSLEnabled {
			certPath := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", cfg.Domain)
			if _, err := os.Stat(certPath); err != nil {
				cfg.SSLEnabled = false
				cfg.ForceHTTPS = false
			}
		}
		// 1. Set OS hostname + /etc/hosts
		_, _ = runCmd(10*time.Second, "hostnamectl", "set-hostname", cfg.Domain)
		_ = updateEtcHosts(cfg.Domain)

		// 2. Ensure ACME webroot exists
		acmeDir := filepath.Join(hostnameWebRoot, ".well-known", "acme-challenge")
		if err := os.MkdirAll(acmeDir, 0755); err != nil {
			return err
		}
		_, _ = runCmd(5*time.Second, "chown", "-R", "www-data:www-data", hostnameWebRoot)
	}

	d.SetHostnameConfig(cfg)
	_ = d.ensureDefaultVHostAssets()
	return d.syncHostnameWebConfigs(cfg, sites, true)
}

func (d *LinuxDriver) syncHostnameWebConfigs(cfg store.HostnameConfig, sites []store.Site, reload bool) error {
	// 1. Nginx config
	if cfg.Domain == "" {
		_ = os.Remove(hostnameNginxEnab)
		_ = os.Remove(hostnameNginxAvail)
	} else {
		_ = os.MkdirAll(filepath.Dir(hostnameNginxAvail), 0755)
		_ = os.WriteFile(hostnameNginxAvail, []byte(RenderNginxHostnameConfig(cfg)), 0644)
		if _, err := os.Lstat(hostnameNginxEnab); os.IsNotExist(err) {
			_ = os.Symlink(hostnameNginxAvail, hostnameNginxEnab)
		}
	}

	// 2. LiteSpeed Enterprise config
	if d.isLiteSpeedInstalled() {
		if cfg.Domain == "" {
			_ = os.Remove(hostnameLSWSConf)
		} else {
			_ = os.MkdirAll(lswsSitesDir, 0755)
			if _, err := os.Stat(lswsMasterConf); os.IsNotExist(err) {
				_ = os.WriteFile(lswsMasterConf, []byte(RenderLiteSpeedMasterConfig(lswsSitesDir)), 0644)
			}
			_ = os.WriteFile(hostnameLSWSConf, []byte(RenderLiteSpeedHostnameConfig(cfg)), 0644)
		}
	}

	// 3. OpenLiteSpeed config
	if d.isOpenLiteSpeedInstalled() {
		_ = d.SyncOpenLiteSpeedSites(sites, false)
	}

	if !reload {
		return nil
	}

	switch d.GetActiveEngine() {
	case "litespeed":
		if d.isLiteSpeedActive() {
			_, err := runCmd(20*time.Second, lswsCtrl, "reload")
			return err
		}
	case "openlitespeed":
		if d.isOpenLiteSpeedActive() {
			_, err := runCmd(20*time.Second, olsCtrl, "reload")
			return err
		}
	default:
		if _, err := runCmd(15*time.Second, "nginx", "-t"); err != nil {
			_ = os.Remove(hostnameNginxEnab)
			return fmt.Errorf("nginx hostname config validation failed: %w", err)
		}
		_, err := runCmd(15*time.Second, "systemctl", "reload", "nginx")
		return err
	}
	return nil
}

func (d *LinuxDriver) IssueHostnameSSL(cfg *store.HostnameConfig, sites []store.Site, email string) (*SSLResult, error) {
	cfg.Domain = strings.ToLower(strings.TrimSpace(cfg.Domain))
	if err := ValidateDomain(cfg.Domain); err != nil {
		return nil, errors.New("configure a valid hostname domain first before issuing SSL")
	}

	// Ensure HTTP vhost & ACME webroot are active before Certbot runs
	if err := d.ConfigureHostname(*cfg, sites); err != nil {
		return nil, err
	}

	args := []string{
		"certonly", "--webroot", "-w", hostnameWebRoot,
		"--non-interactive", "--agree-tos", "--keep-until-expiring",
		"-d", cfg.Domain,
	}
	email = strings.TrimSpace(email)
	if email != "" {
		args = append(args, "-m", email)
		cfg.Email = email
	} else {
		args = append(args, "--register-unsafely-without-email")
	}

	out, err := runCmd(90*time.Second, "certbot", args...)
	if err != nil {
		return nil, fmt.Errorf("Let's Encrypt SSL failed for hostname %s (ensure DNS A record points to this server): %s", cfg.Domain, out)
	}

	cfg.SSLEnabled = true
	cfg.ForceHTTPS = true
	info, _ := d.CheckSSLInfo(cfg.Domain)
	if info != nil && info.Enabled {
		cfg.SSLIssuer = info.Issuer
		cfg.SSLExpiresAt = info.ExpiresAt
	} else {
		cfg.SSLIssuer = "Let's Encrypt"
	}

	d.SetHostnameConfig(*cfg)
	_ = d.ensureDefaultVHostAssets()
	if err := d.syncHostnameWebConfigs(*cfg, sites, true); err != nil {
		return nil, err
	}

	// Open direct panel HTTPS port 8443 in UFW if active
	if out, err := runCmd(5*time.Second, "ufw", "status"); err == nil && strings.Contains(out, "Status: active") {
		_, _ = runCmd(10*time.Second, "ufw", "allow", "8443/tcp")
	}

	// Optionally sync Pure-FTPd FTPS certificate with the new trusted Let's Encrypt cert
	if cfg.SyncPureFTPd {
		_ = d.syncPureFTPdCert(cfg.Domain)
	}

	if info == nil {
		info = &SSLResult{Enabled: true, Issuer: "Let's Encrypt"}
	}
	info.Message = "Hostname Let's Encrypt SSL issued and activated"
	return info, nil
}

func (d *LinuxDriver) RenewHostnameSSL(cfg *store.HostnameConfig) (*SSLResult, error) {
	if err := ValidateDomain(cfg.Domain); err != nil {
		return nil, err
	}
	out, err := runCmd(90*time.Second, "certbot", "renew", "--cert-name", cfg.Domain, "--non-interactive")
	if err != nil {
		return nil, fmt.Errorf("hostname SSL renewal failed: %s", out)
	}
	switch d.GetActiveEngine() {
	case "litespeed":
		_ = d.ControlLiteSpeed("reload")
	case "openlitespeed":
		_ = d.ControlOpenLiteSpeed("reload")
	default:
		_, _ = runCmd(15*time.Second, "systemctl", "reload", "nginx")
	}
	if cfg.SyncPureFTPd {
		_ = d.syncPureFTPdCert(cfg.Domain)
	}
	info, _ := d.CheckSSLInfo(cfg.Domain)
	if info != nil && info.Enabled {
		cfg.SSLIssuer = info.Issuer
		cfg.SSLExpiresAt = info.ExpiresAt
	} else {
		info = &SSLResult{Enabled: true, Issuer: "Let's Encrypt"}
	}
	info.Message = "Hostname SSL certificate renewed"
	return info, nil
}

func (d *LinuxDriver) RemoveHostnameSSL(cfg *store.HostnameConfig, sites []store.Site) error {
	cfg.SSLEnabled = false
	cfg.ForceHTTPS = false
	cfg.SSLIssuer = ""
	cfg.SSLExpiresAt = ""
	d.SetHostnameConfig(*cfg)
	_ = d.ensureDefaultVHostAssets()
	return d.syncHostnameWebConfigs(*cfg, sites, true)
}

func (d *LinuxDriver) syncPureFTPdCert(domain string) error {
	keyPath := fmt.Sprintf("/etc/letsencrypt/live/%s/privkey.pem", domain)
	fullPath := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", domain)
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return err
	}
	fullBytes, err := os.ReadFile(fullPath)
	if err != nil {
		return err
	}
	_ = os.MkdirAll(filepath.Dir(pureFTPdCertPath), 0700)
	combined := append(append([]byte{}, keyBytes...), '\n')
	combined = append(combined, fullBytes...)
	if err := os.WriteFile(pureFTPdCertPath, combined, 0600); err != nil {
		return err
	}
	_, _ = runCmd(15*time.Second, "systemctl", "reload-or-restart", "pure-ftpd")
	return nil
}

func updateEtcHosts(fqdn string) error {
	b, err := os.ReadFile("/etc/hosts")
	if err != nil {
		return err
	}
	short := fqdn
	if idx := strings.Index(fqdn, "."); idx > 0 {
		short = fqdn[:idx]
	}
	var out []string
	replaced := false
	for _, line := range strings.Split(string(b), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "127.0.1.1 ") || strings.HasPrefix(trimmed, "127.0.1.1\t") {
			out = append(out, fmt.Sprintf("127.0.1.1\t%s %s", fqdn, short))
			replaced = true
		} else {
			out = append(out, line)
		}
	}
	if !replaced {
		out = append(out, fmt.Sprintf("127.0.1.1\t%s %s", fqdn, short))
	}
	return os.WriteFile("/etc/hosts", []byte(strings.Join(out, "\n")), 0644)
}

// RenderNginxHostnameConfig renders the reverse-proxy Nginx config for the server hostname -> VeloPanel.
func RenderNginxHostnameConfig(cfg store.HostnameConfig) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Managed by VeloPanel — Server Hostname Panel Proxy (%s)\n", cfg.Domain))

	if cfg.SSLEnabled && cfg.ForceHTTPS {
		b.WriteString(fmt.Sprintf(`server {
    listen 80;
    listen [::]:80;
    server_name %s;

    location ^~ /.well-known/acme-challenge/ {
        root %s;
        allow all;
    }

    location / {
        return 301 https://$host$request_uri;
    }
}

`, cfg.Domain, hostnameWebRoot))
	}

	b.WriteString("server {\n")
	if !cfg.SSLEnabled || !cfg.ForceHTTPS {
		b.WriteString("    listen 80;\n")
		b.WriteString("    listen [::]:80;\n")
	}
	if cfg.SSLEnabled {
		b.WriteString("    listen 443 ssl http2;\n")
		b.WriteString("    listen [::]:443 ssl http2;\n")
		b.WriteString(fmt.Sprintf("    ssl_certificate /etc/letsencrypt/live/%s/fullchain.pem;\n", cfg.Domain))
		b.WriteString(fmt.Sprintf("    ssl_certificate_key /etc/letsencrypt/live/%s/privkey.pem;\n", cfg.Domain))
		b.WriteString("    ssl_protocols TLSv1.2 TLSv1.3;\n")
		b.WriteString("    ssl_prefer_server_ciphers off;\n")
		b.WriteString("    ssl_session_cache shared:SSL:10m;\n")
		b.WriteString("    ssl_session_timeout 1d;\n")
	}

	b.WriteString(fmt.Sprintf(`    server_name %s;
    client_max_body_size 256M;

    location ^~ /.well-known/acme-challenge/ {
        root %s;
        allow all;
    }

    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
}
`, cfg.Domain, hostnameWebRoot, panelHTTPPort()))

	return b.String()
}

// RenderLiteSpeedHostnameConfig renders the Apache/LSWS Enterprise VirtualHost for the server hostname -> VeloPanel.
func RenderLiteSpeedHostnameConfig(cfg store.HostnameConfig) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Managed by VeloPanel — LiteSpeed Enterprise Hostname Panel Proxy (%s)\n", cfg.Domain))

	forceHTTPSBlock := ""
	if cfg.SSLEnabled && cfg.ForceHTTPS {
		forceHTTPSBlock = `    RewriteEngine On
    RewriteCond %{REQUEST_URI} !^/\.well-known/acme-challenge/
    RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [L,R=301]
`
	}

	proxyBlockHTTP := ""
	if !cfg.SSLEnabled || !cfg.ForceHTTPS {
		proxyBlockHTTP = fmt.Sprintf(`    ProxyPreserveHost On
    ProxyPass /.well-known/acme-challenge !
    ProxyPass / http://127.0.0.1:%d/
    ProxyPassReverse / http://127.0.0.1:%d/
`, panelHTTPPort(), panelHTTPPort())
	}

	b.WriteString(fmt.Sprintf(`<VirtualHost *:80>
    ServerName %s
    DocumentRoot %s

    <Directory "%s">
        Options FollowSymLinks
        AllowOverride None
        Require all granted
    </Directory>

%s%s</VirtualHost>
`, cfg.Domain, hostnameWebRoot, hostnameWebRoot, forceHTTPSBlock, proxyBlockHTTP))

	if cfg.SSLEnabled {
		b.WriteString(fmt.Sprintf(`
<VirtualHost *:443>
    ServerName %s
    DocumentRoot %s

    SSLEngine on
    SSLCertificateFile /etc/letsencrypt/live/%s/fullchain.pem
    SSLCertificateKeyFile /etc/letsencrypt/live/%s/privkey.pem
    SSLProtocol all -SSLv3 -TLSv1 -TLSv1.1

    <Directory "%s">
        Options FollowSymLinks
        AllowOverride None
        Require all granted
    </Directory>

    ProxyPreserveHost On
    RequestHeader set X-Forwarded-Proto "https"
    ProxyPass /.well-known/acme-challenge !
    ProxyPass / http://127.0.0.1:%d/
    ProxyPassReverse / http://127.0.0.1:%d/
</VirtualHost>
`, cfg.Domain, hostnameWebRoot, cfg.Domain, cfg.Domain, hostnameWebRoot, panelHTTPPort(), panelHTTPPort()))
	}

	return b.String()
}

// RenderOLSHostnameVHostConfig renders /usr/local/ols/conf/vhosts/_velopanel-hostname/vhconf.conf.
func RenderOLSHostnameVHostConfig(cfg store.HostnameConfig) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`# Managed by VeloPanel — OpenLiteSpeed Hostname Panel Proxy (%s)
docRoot                   %s
vhDomain                  %s
enableGzip                1

errorlog /var/log/ols/_velopanel-hostname.error.log {
  useServer               0
  logLevel                WARN
  rollingSize             10M
}

accesslog /var/log/ols/_velopanel-hostname.access.log {
  useServer               0
  rollingSize             10M
  keepDays                30
}

accessControl  {
  allow                   ALL
}

context /.well-known/acme-challenge/ {
  location                %s/.well-known/acme-challenge/
  allowBrowse             1
}

context / {
  type                    proxy
  handler                 velopanel_backend
  addDefaultCharset       off
}
`, cfg.Domain, hostnameWebRoot, cfg.Domain, hostnameWebRoot))

	if cfg.SSLEnabled && cfg.ForceHTTPS {
		b.WriteString(`
rewrite  {
  enable                  1
  rules                   <<<END_rules
RewriteCond %{HTTPS} !=on
RewriteCond %{REQUEST_URI} !^/\.well-known/acme-challenge/
RewriteRule ^(.*)$ https://%{HTTP_HOST}/$1 [R=301,L]
END_rules
}
`)
	}

	if cfg.SSLEnabled {
		b.WriteString(fmt.Sprintf(`
vhssl  {
  keyFile                 /etc/letsencrypt/live/%s/privkey.pem
  certFile                /etc/letsencrypt/live/%s/fullchain.pem
  certChain               1
  sslProtocol             24
  enableECDHE             1
}
`, cfg.Domain, cfg.Domain))
	}

	return b.String()
}
