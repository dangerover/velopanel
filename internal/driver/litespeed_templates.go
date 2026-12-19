package driver

import (
	"fmt"
	"path/filepath"
	"strings"

	"velopanel/internal/store"
)

// RenderLiteSpeedMasterConfig renders the Apache-compatible master config loaded by LiteSpeed Enterprise.
func RenderLiteSpeedMasterConfig(sitesDir string) string {
	return fmt.Sprintf(`# Managed by VeloPanel — LiteSpeed Web Server Enterprise Master Config
ServerRoot /etc/velopanel/litespeed
User www-data
Group www-data

Listen 80
Listen 443
Listen 8081

# Built-in phpMyAdmin VHost for LiteSpeed Enterprise
<VirtualHost *:8081>
    ServerName _
    DocumentRoot /usr/share/velopanel-pma
    <Directory "/usr/share/velopanel-pma">
        Options FollowSymLinks
        AllowOverride All
        Require all granted
    </Directory>
    AddType application/x-httpd-lsphp83 .php
</VirtualHost>

TypesConfig /etc/mime.types
DirectoryIndex index.php index.html index.htm

# Global LiteSpeed Enterprise Performance, HTTP/3 QUIC & LSCache Defaults
<IfModule LiteSpeed>
    CacheRoot /var/cache/lsws/
    CacheEngine on
    EnableQuic on
</IfModule>

<Directory /var/www>
    Options FollowSymLinks
    AllowOverride All
    Require all granted
</Directory>

# Multi-PHP LSPHP Handlers (7.4, 8.1, 8.2, 8.3, 8.4, 8.5, 8.6)
<IfModule LiteSpeed>
    AddHandler application/x-httpd-lsphp74 .php74
    AddHandler application/x-httpd-lsphp81 .php81
    AddHandler application/x-httpd-lsphp82 .php82
    AddHandler application/x-httpd-lsphp83 .php83
    AddHandler application/x-httpd-lsphp84 .php84
    AddHandler application/x-httpd-lsphp85 .php85
    AddHandler application/x-httpd-lsphp86 .php86
</IfModule>

# Default catch-all VirtualHosts for raw IP / unconfigured domains (must appear before site includes)
<VirtualHost *:80>
    ServerName _default_
    DocumentRoot /var/www/_velopanel_default
    <Directory "/var/www/_velopanel_default">
        Options -Indexes
        AllowOverride None
        Require all granted
    </Directory>
</VirtualHost>

<VirtualHost *:443>
    ServerName _default_
    DocumentRoot /var/www/_velopanel_default
    SSLEngine on
    SSLCertificateFile /etc/velopanel/ssl/default.crt
    SSLCertificateKeyFile /etc/velopanel/ssl/default.key
    SSLProtocol all -SSLv3 -TLSv1 -TLSv1.1
    <Directory "/var/www/_velopanel_default">
        Options -Indexes
        AllowOverride None
        Require all granted
    </Directory>
</VirtualHost>

IncludeOptional %s/*.conf
`, filepath.ToSlash(sitesDir))
}

// RenderLiteSpeedVHost renders an Apache/LSWS Enterprise VirtualHost with full .htaccess, LSPHP, SSL, and LSCache support.
func RenderLiteSpeedVHost(site *store.Site) string {
	docRoot := filepath.ToSlash(filepath.Join(site.RootDir, site.PublicSubdir))
	accessLog := fmt.Sprintf("/var/log/lsws/%s.access.log", site.Domain)
	errorLog := fmt.Sprintf("/var/log/lsws/%s.error.log", site.Domain)

	var aliasesLine string
	var cleanAliases []string
	for _, a := range site.Aliases {
		a = strings.TrimSpace(a)
		if a != "" && a != site.Domain {
			cleanAliases = append(cleanAliases, a)
		}
	}
	if len(cleanAliases) > 0 {
		aliasesLine = fmt.Sprintf("    ServerAlias %s\n", strings.Join(cleanAliases, " "))
	}

	phpHandler := ""
	if site.Preset != "static" && site.Preset != "nodejs" && site.PHPVersion != "" && site.PHPVersion != "none" {
		shortVer := strings.ReplaceAll(site.PHPVersion, ".", "")
		phpHandler = fmt.Sprintf("    AddType application/x-httpd-lsphp%s .php\n", shortVer)
	}

	nodeProxyBlock := ""
	if site.Preset == "nodejs" {
		port := 3000
		if site.Node != nil && site.Node.Port > 0 {
			port = site.Node.Port
		}
		nodeProxyBlock = fmt.Sprintf(`    ProxyPreserveHost On
    ProxyPass /.well-known/acme-challenge/ !
    RewriteEngine On
    RewriteCond %%{HTTP:Upgrade} =websocket [NC]
    RewriteRule ^/(.*)$ ws://127.0.0.1:%d/$1 [P,L]
    ProxyPass / http://127.0.0.1:%d/
    ProxyPassReverse / http://127.0.0.1:%d/
`, port, port, port)
	}

	lsCacheDirective := "CacheLookup off"
	if site.Preset != "nodejs" && (site.LSCacheEnabled || site.Preset == "wordpress") {
		lsCacheDirective = "CacheLookup on"
	}

	rewriteBlock := ""
	if site.Preset == "wordpress" || site.Preset == "laravel" || site.Preset == "mvc" {
		rewriteBlock = `        RewriteEngine On
        RewriteCond %{REQUEST_FILENAME} !-f
        RewriteCond %{REQUEST_FILENAME} !-d
        RewriteRule ^ index.php [L]
`
	}

	forceHTTPSBlock := ""
	if site.SSLEnabled && site.ForceHTTPS {
		forceHTTPSBlock = `    RewriteEngine On
    RewriteCond %{REQUEST_URI} !^/\.well-known/acme-challenge/
    RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [L,R=301]
`
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Managed by VeloPanel — LiteSpeed Enterprise VHost for %s (Preset: %s, PHP: %s)\n", site.Domain, site.Preset, site.PHPVersion))
	b.WriteString(fmt.Sprintf(`<VirtualHost *:80>
    ServerName %s
%s    DocumentRoot %s

    ErrorLog %s
    CustomLog %s combined

    <Directory "%s">
        Options FollowSymLinks
        AllowOverride All
        Require all granted
%s    </Directory>

%s%s%s    <IfModule LiteSpeed>
        %s
    </IfModule>
</VirtualHost>
`, site.Domain, aliasesLine, docRoot, errorLog, accessLog, docRoot, rewriteBlock, forceHTTPSBlock, nodeProxyBlock, phpHandler, lsCacheDirective))

	if site.SSLEnabled {
		b.WriteString(fmt.Sprintf(`
<VirtualHost *:443>
    ServerName %s
%s    DocumentRoot %s

    SSLEngine on
    SSLCertificateFile /etc/letsencrypt/live/%s/fullchain.pem
    SSLCertificateKeyFile /etc/letsencrypt/live/%s/privkey.pem
    SSLProtocol all -SSLv3 -TLSv1 -TLSv1.1

    ErrorLog %s
    CustomLog %s combined

    <Directory "%s">
        Options FollowSymLinks
        AllowOverride All
        Require all granted
%s    </Directory>

%s%s    <IfModule LiteSpeed>
        %s
        EnableQuic on
    </IfModule>
</VirtualHost>
`, site.Domain, aliasesLine, docRoot, site.Domain, site.Domain, errorLog, accessLog, docRoot, rewriteBlock, nodeProxyBlock, phpHandler, lsCacheDirective))
	}

	return b.String()
}
