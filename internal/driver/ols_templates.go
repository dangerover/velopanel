package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"velopanel/internal/store"
)

func resolveOLSLSPHP(ver string) string {
	short := strings.ReplaceAll(ver, ".", "")
	if short != "" {
		if _, err := os.Stat(fmt.Sprintf("/usr/local/lsws/lsphp%s/bin/lsphp", short)); err == nil {
			return "lsphp" + short
		}
	}
	for _, fallback := range []string{"84", "83", "85", "86", "82", "81", "74"} {
		if _, err := os.Stat(fmt.Sprintf("/usr/local/lsws/lsphp%s/bin/lsphp", fallback)); err == nil {
			return "lsphp" + fallback
		}
	}
	return "lsphp83"
}

// RenderOLSMasterConfig builds /usr/local/ols/conf/httpd_config.conf with all sites, LSPHP handlers, hostname proxy, and phpMyAdmin (:8081).
func RenderOLSMasterConfig(sites []store.Site, hostnameCfg store.HostnameConfig) string {
	var b strings.Builder
	b.WriteString(`# Managed by VeloPanel — OpenLiteSpeed Master Config
serverName                $HOSTNAME
user                      www-data
group                     www-data
priority                  0
inMemBufSize              60M
swappingDir               /tmp/lshttpd/swap
autoFix503                1
gracefulRestartTimeout    300
mime                      conf/mime.properties
showVersionNumber         0
adminEmails               root@localhost
disableWebAdmin           0

errorlog /var/log/ols/server.error.log {
  logLevel                WARN
  debugLevel              0
  rollingSize             10M
  enableStderrLog         1
}

accesslog /var/log/ols/server.access.log {
  rollingSize             10M
  keepDays                30
}

indexFiles                index.php, index.html, index.htm

tuning  {
  maxConnections          10000
  maxSSLConnections       10000
  connTimeout             300
  maxKeepAliveReq         10000
  keepAliveTimeout        5
  sndBufSize              0
  rcvBufSize              0
  maxReqURLLen            32768
  maxReqHeaderSize        65536
  maxReqBodySize          256M
  enableGzipCompress      1
  enableBrCompress        4
  quicEnable              1
  quicShmDir              /dev/shm/ols
}

CGIRLimit  {
  maxCGIInstances         20
  minUID                  11
  minGID                  10
  priority                0
  CPUSoftLimit            10
  CPUHardLimit            50
  memSoftLimit            2047M
  memHardLimit            2047M
  procSoftLimit           400
  procHardLimit           450
}

accessControl  {
  allow                   ALL
}

module cache {
  ls_enabled              1
  checkPrivateCache       1
  checkPublicCache        1
  maxCacheObjSize         10000000
  maxStaleAge             200
  qsCache                 1
  reqCookieCache          1
  respCookieCache         1
  ignoreReqCacheCtrl      1
  ignoreRespCacheCtrl     0
  enableCache             0
  expireInSeconds         3600
  enablePrivateCache      0
  privateExpireInSeconds  3600
  storagePath             /var/cache/ols
}

`)

	// Register all installed LSPHP external processors (symlinked into /usr/local/ols/lsphpXX)
	for _, short := range []string{"74", "81", "82", "83", "84", "85", "86"} {
		bin := fmt.Sprintf("/usr/local/lsws/lsphp%s/bin/lsphp", short)
		if _, err := os.Stat(bin); err != nil {
			continue
		}
		b.WriteString(fmt.Sprintf(`extprocessor lsphp%s {
  type                    lsapi
  address                 uds://usr/local/ols/extapp-sock/ols-lsphp%s.sock
  maxConns                35
  env                     PHP_LSAPI_CHILDREN=35
  env                     LSAPI_AVOID_FORK=200M
  initTimeout             60
  retryTimeout            0
  persistConn             1
  respBuffer              0
  autoStart               1
  path                    lsphp%s/bin/lsphp
  backlog                 100
  instances               1
  priority                0
  memSoftLimit            2047M
  memHardLimit            2047M
  procSoftLimit           1400
  procHardLimit           1500
}

`, short, short, short))
	}

	// Default catch-all virtualhost for raw IP / unconfigured domains
	b.WriteString(`virtualhost _velopanel-default {
  vhRoot                  /var/www/_velopanel_default
  configFile              /usr/local/ols/conf/vhosts/_velopanel-default/vhconf.conf
  allowSymbolLink         0
  enableScript            0
  restrained              1
}

`)

	// Default phpMyAdmin virtualhost on :8081
	b.WriteString(`virtualhost velopanel-pma {
  vhRoot                  /usr/share/velopanel-pma
  configFile              /usr/local/ols/conf/vhosts/velopanel-pma/vhconf.conf
  allowSymbolLink         1
  enableScript            1
  restrained              0
}

virtualhost velopanel-webmail {
  vhRoot                  /usr/share/velopanel-webmail
  configFile              /usr/local/ols/conf/vhosts/velopanel-webmail/vhconf.conf
  allowSymbolLink         1
  enableScript            1
  restrained              0
}

virtualhost velopanel-adminer {
  vhRoot                  /usr/share/velopanel-adminer
  configFile              /usr/local/ols/conf/vhosts/velopanel-adminer/vhconf.conf
  allowSymbolLink         1
  enableScript            1
  restrained              0
}

`)

	// Optional Server Hostname reverse-proxy virtualhost to the panel listener
	if hostnameCfg.Domain != "" {
		fmt.Fprintf(&b, `extprocessor velopanel_backend {
  type                    proxy
  address                 127.0.0.1:%d
  maxConns                100
  pcKeepAliveTimeout      60
  initTimeout             60
  retryTimeout            0
  respBuffer              0
}

virtualhost _velopanel-hostname {
  vhRoot                  /var/www/_velopanel_hostname
  configFile              /usr/local/ols/conf/vhosts/_velopanel-hostname/vhconf.conf
  allowSymbolLink         1
  enableScript            0
  restrained              0
}

`, panelHTTPPort())
	}

	// Site virtualhosts (and Node.js reverse proxy external processors)
	for _, st := range sites {
		if st.Preset == "nodejs" {
			port := 3000
			if st.Node != nil && st.Node.Port > 0 {
				port = st.Node.Port
			}
			b.WriteString(fmt.Sprintf(`extprocessor %s {
  type                    proxy
  address                 127.0.0.1:%d
  maxConns                100
  pcKeepAliveTimeout      60
  initTimeout             60
  retryTimeout            0
  respBuffer              0
}

`, NodeOLSProxyName(st.Domain), port))
		}
		b.WriteString(fmt.Sprintf(`virtualhost %s {
  vhRoot                  %s
  configFile              /usr/local/ols/conf/vhosts/%s/vhconf.conf
  allowSymbolLink         1
  enableScript            1
  restrained              0
}

`, st.Domain, filepath.ToSlash(st.RootDir), st.Domain))
	}

	// HTTP Listener (:80)
	b.WriteString("listener HTTP {\n  address                 *:80\n  secure                  0\n")
	if hostnameCfg.Domain != "" {
		b.WriteString(fmt.Sprintf("  map                     _velopanel-hostname %s\n", hostnameCfg.Domain))
	}
	for _, st := range sites {
		domains := []string{st.Domain}
		for _, a := range st.Aliases {
			a = strings.TrimSpace(a)
			if a != "" && a != st.Domain {
				domains = append(domains, a)
			}
		}
		b.WriteString(fmt.Sprintf("  map                     %s %s\n", st.Domain, strings.Join(domains, ", ")))
	}
	b.WriteString("  map                     _velopanel-default *\n")
	b.WriteString("}\n\n")

	// HTTPS Listener (:443) — default catch-all uses self-signed fallback cert; per-vhost vhssl overrides with Let's Encrypt cert
	b.WriteString(`listener HTTPS {
  address                 *:443
  secure                  1
  keyFile                 /etc/velopanel/ssl/default.key
  certFile                /etc/velopanel/ssl/default.crt
  sslProtocol             24
`)
	if hostnameCfg.Domain != "" && hostnameCfg.SSLEnabled {
		b.WriteString(fmt.Sprintf("  map                     _velopanel-hostname %s\n", hostnameCfg.Domain))
	}
	for _, st := range sites {
		if !st.SSLEnabled {
			continue
		}
		domains := []string{st.Domain}
		for _, a := range st.Aliases {
			a = strings.TrimSpace(a)
			if a != "" && a != st.Domain {
				domains = append(domains, a)
			}
		}
		b.WriteString(fmt.Sprintf("  map                     %s %s\n", st.Domain, strings.Join(domains, ", ")))
	}
	b.WriteString("  map                     _velopanel-default *\n")
	b.WriteString("}\n\n")

	// phpMyAdmin (:8081), Webmail (:8082), Adminer (:8083) Listeners
	b.WriteString(`listener PMA {
  address                 *:8081
  secure                  0
  map                     velopanel-pma *
}

listener Webmail {
  address                 *:8082
  secure                  0
  map                     velopanel-webmail *
}

listener Adminer {
  address                 *:8083
  secure                  0
  map                     velopanel-adminer *
}
`)

	return b.String()
}

// RenderOLSAppVHostConfig builds a minimal OpenLiteSpeed VHost config for a built-in PHP web app.
func RenderOLSAppVHostConfig(docRoot string) string {
	handler := resolveOLSLSPHP("8.3")
	return fmt.Sprintf(`docRoot                   %s
vhDomain                  _
enableGzip                1

index  {
  useServer               0
  indexFiles              index.php
}

scripthandler  {
  add                     lsapi:%s php
}

accessControl  {
  allow                   ALL
}
`, docRoot, handler)
}

// RenderOLSPmaVHostConfig builds the OpenLiteSpeed VHost config for phpMyAdmin (:8081).
func RenderOLSPmaVHostConfig() string {
	return RenderOLSAppVHostConfig("/usr/share/velopanel-pma")
}

// RenderOLSVHostConfig builds /usr/local/ols/conf/vhosts/<domain>/vhconf.conf.
func RenderOLSVHostConfig(site *store.Site) string {
	docRoot := filepath.ToSlash(filepath.Join(site.RootDir, site.PublicSubdir))
	handler := resolveOLSLSPHP(site.PHPVersion)

	var rules []string
	if site.SSLEnabled && site.ForceHTTPS {
		rules = append(rules,
			"RewriteCond %{HTTPS} !=on",
			"RewriteCond %{REQUEST_URI} !^/\\.well-known/acme-challenge/",
			"RewriteRule ^(.*)$ https://%{HTTP_HOST}/$1 [R=301,L]",
		)
	}
	for _, rd := range site.Redirects {
		src, err1 := ValidateRedirectPath(rd.SourcePath)
		dst, err2 := ValidateRedirectTarget(rd.TargetURL)
		if err1 != nil || err2 != nil {
			continue
		}
		code := 301
		if rd.StatusCode == 302 {
			code = 302
		}
		trimmed := strings.TrimPrefix(src, "/")
		if rd.PreservePath {
			trimmed = strings.TrimRight(trimmed, "/")
			if trimmed == "" {
				rules = append(rules, fmt.Sprintf("RewriteRule ^(.*)$ %s/$1 [R=%d,L]", strings.TrimRight(dst, "/"), code))
			} else {
				rules = append(rules, fmt.Sprintf("RewriteRule ^%s/?(.*)$ %s/$1 [R=%d,L]", trimmed, strings.TrimRight(dst, "/"), code))
			}
		} else {
			rules = append(rules, fmt.Sprintf("RewriteRule ^%s$ %s [R=%d,L]", trimmed, dst, code))
		}
	}
	if site.Preset == "wordpress" || site.Preset == "laravel" || site.Preset == "mvc" {
		rules = append(rules,
			"RewriteCond %{REQUEST_FILENAME} !-f",
			"RewriteCond %{REQUEST_FILENAME} !-d",
			"RewriteRule ^ /index.php [L]",
		)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf(`# Managed by VeloPanel — OpenLiteSpeed VHost for %s (Preset: %s, PHP: %s)
docRoot                   %s
vhDomain                  %s
enableGzip                1
enableBr                  1

errorlog /var/log/ols/%s.error.log {
  useServer               0
  logLevel                WARN
  rollingSize             10M
}

accesslog /var/log/ols/%s.access.log {
  useServer               0
  rollingSize             10M
  keepDays                30
}

index  {
  useServer               0
  indexFiles              index.php, index.html, index.htm
}

accessControl  {
  allow                   ALL
}
`, site.Domain, site.Preset, site.PHPVersion, docRoot, site.Domain, site.Domain, site.Domain))

	if site.Preset == "nodejs" {
		b.WriteString(fmt.Sprintf(`
context /.well-known/acme-challenge/ {
  location                %s/.well-known/acme-challenge
  allowBrowse             1
}

context / {
  type                    proxy
  handler                 %s
  addDefaultCharset       off
}
`, docRoot, NodeOLSProxyName(site.Domain)))
	} else if site.Preset != "static" && site.PHPVersion != "" && site.PHPVersion != "none" {
		b.WriteString(fmt.Sprintf(`
scripthandler  {
  add                     lsapi:%s php
}
`, handler))
	}

	b.WriteString(`
rewrite  {
  enable                  1
  autoLoadHtaccess        1
`)
	if len(rules) > 0 {
		b.WriteString("  rules                   <<<END_rules\n")
		for _, r := range rules {
			b.WriteString(r + "\n")
		}
		b.WriteString("END_rules\n")
	}
	b.WriteString("}\n")

	for _, pd := range site.ProtectedDirs {
		p, err := ValidateProtectedPath(pd.Path)
		if err != nil || len(pd.Users) == 0 {
			continue
		}
		htFile := HtpasswdFilePath(site.ID, pd.ID)
		label := sanitizeRealmLabel(pd.Label)
		realmName := "vp_" + pd.ID
		b.WriteString(fmt.Sprintf(`
realm %s {
  note                    %s
  userDB  {
    location              %s
  }
}

context %s {
  location                %s%s
  allowBrowse             1
  realm                   %s
  accessControl  {
    allow                 *
  }
}
`, realmName, label, htFile, p, docRoot, p, realmName))
	}

	if site.LSCacheEnabled || site.Preset == "wordpress" {
		b.WriteString(`
module cache {
  ls_enabled              1
  enableCache             1
  enablePrivateCache      1
}
`)
	}

	if site.SSLEnabled {
		b.WriteString(fmt.Sprintf(`
vhssl  {
  keyFile                 /etc/letsencrypt/live/%s/privkey.pem
  certFile                /etc/letsencrypt/live/%s/fullchain.pem
  certChain               1
  sslProtocol             24
  enableECDHE             1
}
`, site.Domain, site.Domain))
	}

	return b.String()
}
