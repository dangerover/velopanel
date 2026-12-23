package driver

import (
	"fmt"
	"path/filepath"
	"strings"

	"velopanel/internal/store"
)

func RenderNginxConfig(site *store.Site) string {
	serverNames := []string{site.Domain}
	for _, a := range site.Aliases {
		a = strings.TrimSpace(a)
		if a != "" && a != site.Domain {
			serverNames = append(serverNames, a)
		}
	}
	serverNameLine := strings.Join(serverNames, " ")

	docRoot := filepath.ToSlash(filepath.Join(site.RootDir, site.PublicSubdir))
	accessLog := fmt.Sprintf("/var/log/nginx/%s.access.log", site.Domain)
	errorLog := fmt.Sprintf("/var/log/nginx/%s.error.log", site.Domain)
	phpSock := fmt.Sprintf("unix:/run/php/php%s-fpm.sock", site.PHPVersion)

	if site.Isolated {
		phpSock = "unix:/run/" + RuntimeUser(site) + ".sock"
	}
	locationBlock := buildLocationBlock(site.Preset, site.PHPVersion, phpSock, site.Node)
	extraToolsBlock := buildNginxRedirectsAndPrivacy(site, phpSock)

	var b strings.Builder
	if site.Preset == "nodejs" {
		port := 3000
		if site.Node != nil && site.Node.Port > 0 {
			port = site.Node.Port
		}
		b.WriteString(fmt.Sprintf("# Managed by VeloPanel — %s (Preset: nodejs, Reverse Proxy -> 127.0.0.1:%d)\n", site.Domain, port))
	} else {
		b.WriteString(fmt.Sprintf("# Managed by VeloPanel — %s (Preset: %s, PHP: %s)\n", site.Domain, site.Preset, site.PHPVersion))
	}

	if site.SSLEnabled && site.ForceHTTPS {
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

`, serverNameLine, docRoot))
	}

	b.WriteString("server {\n")
	if !site.SSLEnabled || !site.ForceHTTPS {
		b.WriteString("    listen 80;\n")
		b.WriteString("    listen [::]:80;\n")
	}
	if site.SSLEnabled {
		b.WriteString("    listen 443 ssl http2;\n")
		b.WriteString("    listen [::]:443 ssl http2;\n")
		b.WriteString(fmt.Sprintf("    ssl_certificate /etc/letsencrypt/live/%s/fullchain.pem;\n", site.Domain))
		b.WriteString(fmt.Sprintf("    ssl_certificate_key /etc/letsencrypt/live/%s/privkey.pem;\n", site.Domain))
		b.WriteString("    ssl_protocols TLSv1.2 TLSv1.3;\n")
		b.WriteString("    ssl_prefer_server_ciphers off;\n")
		b.WriteString("    ssl_session_cache shared:SSL:10m;\n")
		b.WriteString("    ssl_session_timeout 1d;\n")
	}

	if site.Isolated {
		b.WriteString("    disable_symlinks if_not_owner;\n")
		b.WriteString("    if (-f " + TrafficMarker(site.ID) + ") { return 429; }\n")
	}
	if site.Status == "suspended" {
		b.WriteString("    return 503;\n")
	}
	staticBlock := ""
	if site.Preset != "nodejs" {
		staticFallback := "=404"
		if site.PHPVersion != "none" && site.Preset != "static" {
			staticFallback = "/index.php?$query_string"
		}
		staticBlock = fmt.Sprintf(`
    # Static asset browser caching (falls back to PHP for dynamic image routes like /captcha.png)
    location ~* \.(jpg|jpeg|png|gif|ico|css|js|webp|woff2?|svg|ttf|eot)$ {
        expires 30d;
        add_header Cache-Control "public, no-transform";
        try_files $uri %s;
    }
`, staticFallback)
	}

	b.WriteString(fmt.Sprintf(`    server_name %s;
    root %s;
    index index.php index.html index.htm;

    client_max_body_size 256M;

    access_log %s;
    error_log %s;

    # Security headers
    add_header X-Frame-Options "SAMEORIGIN" always;
    add_header X-Content-Type-Options "nosniff" always;

    # Gzip compression
    gzip on;
    gzip_vary on;
    gzip_min_length 1024;
    gzip_types text/plain text/css application/json application/javascript text/xml application/xml image/svg+xml;

    location ^~ /.well-known/acme-challenge/ {
        allow all;
    }

    # Block hidden files (.env, .git, .htaccess)
    location ~ /\.(?!well-known).* {
        deny all;
    }

%s%s%s}
`, serverNameLine, docRoot, accessLog, errorLog, extraToolsBlock, locationBlock, staticBlock))

	return b.String()
}

func buildNginxRedirectsAndPrivacy(site *store.Site, phpSock string) string {
	var b strings.Builder
	for _, rd := range site.Redirects {
		src, err1 := ValidateRedirectPath(rd.SourcePath)
		dst, err2 := ValidateRedirectTarget(rd.TargetURL)
		if err1 != nil || err2 != nil {
			continue
		}
		code := 301
		flag := "permanent"
		if rd.StatusCode == 302 {
			code = 302
			flag = "redirect"
		}
		if rd.PreservePath {
			prefix := strings.TrimRight(src, "/")
			if prefix == "" {
				b.WriteString(fmt.Sprintf("    location / {\n        return %d %s$request_uri;\n    }\n\n", code, strings.TrimRight(dst, "/")))
			} else {
				b.WriteString(fmt.Sprintf("    location ^~ %s {\n        rewrite ^%s/?(.*)$ %s/$1 %s;\n    }\n\n", prefix, prefix, strings.TrimRight(dst, "/"), flag))
			}
		} else {
			b.WriteString(fmt.Sprintf("    location = %s {\n        return %d %s;\n    }\n\n", src, code, dst))
		}
	}
	for _, pd := range site.ProtectedDirs {
		p, err := ValidateProtectedPath(pd.Path)
		if err != nil || len(pd.Users) == 0 {
			continue
		}
		htFile := HtpasswdFilePath(site.ID, pd.ID)
		label := sanitizeRealmLabel(pd.Label)
		b.WriteString(fmt.Sprintf("    # Directory Privacy: %s\n", p))
		b.WriteString(fmt.Sprintf("    location ^~ %s {\n", p))
		b.WriteString(fmt.Sprintf("        auth_basic \"%s\";\n", label))
		b.WriteString(fmt.Sprintf("        auth_basic_user_file %s;\n", htFile))
		if site.Preset != "static" && site.Preset != "nodejs" && site.PHPVersion != "" && site.PHPVersion != "none" {
			b.WriteString("        try_files $uri $uri/ /index.php?$query_string;\n")
			b.WriteString(fmt.Sprintf(`        location ~ \.php$ {
            try_files $uri =404;
            include fastcgi_params;
            fastcgi_index index.php;
            fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;
            fastcgi_pass %s;
            fastcgi_read_timeout 300;
        }
`, phpSock))
		} else {
			b.WriteString("        try_files $uri $uri/ =404;\n")
		}
		b.WriteString("    }\n\n")
	}
	return b.String()
}

func buildLocationBlock(preset, phpVersion, phpSock string, nodeCfg *store.NodeConfig) string {
	if preset == "nodejs" {
		port := 3000
		if nodeCfg != nil && nodeCfg.Port > 0 {
			port = nodeCfg.Port
		}
		return fmt.Sprintf(`    # Node.js Reverse Proxy (HTTP/1.1 + WebSocket)
    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $host;
        proxy_cache_bypass $http_upgrade;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
        proxy_buffering off;
    }
`, port)
	}
	phpBlock := ""
	if preset != "static" && phpVersion != "" && phpVersion != "none" {
		phpBlock = fmt.Sprintf(`
    location ~ \.php$ {
        try_files $uri =404;
        include fastcgi_params;
        fastcgi_index index.php;
        fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;
        fastcgi_pass %s;
        fastcgi_read_timeout 300;
        fastcgi_buffers 16 16k;
        fastcgi_buffer_size 32k;
    }
`, phpSock)
	}

	switch preset {
	case "wordpress":
		return fmt.Sprintf(`    location / {
        try_files $uri $uri/ /index.php?$args;
    }

    location = /xmlrpc.php {
        deny all;
    }

    location ~* /(?:uploads|files)/.*\.php$ {
        deny all;
    }
%s`, phpBlock)
	case "laravel", "mvc":
		return fmt.Sprintf(`    location / {
        try_files $uri $uri/ /index.php?$query_string;
    }
%s`, phpBlock)
	case "static":
		return `    location / {
        try_files $uri $uri/ /index.html;
    }
`
	default: // "php"
		return fmt.Sprintf(`    location / {
        try_files $uri $uri/ /index.php?$query_string;
    }
%s`, phpBlock)
	}
}

func DefaultWelcomePHP(domain string) string {
	return fmt.Sprintf(`<?php
$phpVersion = phpversion();
$serverSoft = $_SERVER['SERVER_SOFTWARE'] ?? 'Nginx';
$domain = htmlspecialchars($_SERVER['HTTP_HOST'] ?? '%s', ENT_QUOTES, 'UTF-8');
?>
<!DOCTYPE html>
<html lang="tr">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title><?= $domain ?> — VeloPanel ile Hazir</title>
  <style>
    body { margin:0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0b1120; color: #e2e8f0; display:flex; min-height:100vh; align-items:center; justify-content:center; }
    .card { background:#111827; border:1px solid #1e293b; border-radius:16px; padding:40px; max-width:540px; width:90%%; box-shadow:0 20px 50px rgba(0,0,0,.45); }
    .badge { display:inline-block; background:rgba(16,185,129,.15); color:#34d399; border:1px solid rgba(16,185,129,.35); padding:4px 12px; border-radius:999px; font-size:13px; font-weight:600; margin-bottom:16px; }
    h1 { margin:0 0 10px; font-size:26px; color:#f8fafc; }
    p { margin:0 0 24px; color:#94a3b8; line-height:1.6; }
    .grid { display:grid; grid-template-columns:1fr 1fr; gap:12px; }
    .stat { background:#0f172a; border:1px solid #1e293b; border-radius:10px; padding:12px 14px; }
    .label { font-size:12px; color:#64748b; text-transform:uppercase; letter-spacing:.05em; }
    .val { font-size:16px; font-weight:600; color:#38bdf8; margin-top:4px; }
  </style>
</head>
<body>
  <div class="card">
    <span class="badge">VeloPanel Aktif</span>
    <h1><?= $domain ?></h1>
    <p>Bu alan adi VeloPanel uzerinde basariyla olusturuldu. PHP scriptinizi Dosya Yoneticisi veya SFTP uzerinden bu dizine yukleyerek hemen yayina alabilirsiniz.</p>
    <div class="grid">
      <div class="stat"><div class="label">PHP Surumu</div><div class="val">PHP <?= $phpVersion ?></div></div>
      <div class="stat"><div class="label">Web Sunucusu</div><div class="val"><?= htmlspecialchars($serverSoft) ?></div></div>
    </div>
  </div>
</body>
</html>
`, domain)
}
