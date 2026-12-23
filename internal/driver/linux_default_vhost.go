package driver

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"time"

	"velopanel/internal/config"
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

// RenderDefaultLandingHTML generates the public IP / unconfigured-domain landing page
// showing VeloPanel's feature showcase and public control panel access methods (without exposing secrets or customer sites).
func RenderDefaultLandingHTML(serverIP string, hCfg store.HostnameConfig) string {
	ports := config.ListenersFromEnv().Ports()
	adminPort, adminTLS := fmt.Sprint(ports.Admin), fmt.Sprint(ports.AdminTLS)
	hostingPort, hostingTLS := fmt.Sprint(ports.Hosting), fmt.Sprint(ports.HostingTLS)
	safeIP := html.EscapeString(serverIP)
	safeHost := html.EscapeString(hCfg.Domain)

	hostnameCard := ""
	if hCfg.Domain != "" && hCfg.SSLEnabled {
		hostnameCard = fmt.Sprintf(`
        <a class="access-card highlight" href="https://%s" target="_blank" rel="noreferrer">
          <div class="ac-top">
            <span class="ac-icon emerald">🔒</span>
            <span class="ac-badge emerald" data-tr="Önerilen • HTTPS" data-en="Recommended • HTTPS">Recommended • HTTPS</span>
          </div>
          <div class="ac-title" data-tr="Güvenli Panel Girişi (SSL)" data-en="Secure Panel Login (SSL)">Secure Panel Login (SSL)</div>
          <div class="ac-url">https://%s</div>
          <div class="ac-desc" data-tr="Let's Encrypt SSL sertifikalı yönetici & müşteri paneli girişi." data-en="Encrypted Admin & Customer control panel over standard port 443.">Encrypted Admin &amp; Customer control panel over standard port 443.</div>
        </a>
        <a class="access-card" href="https://%s:` + adminTLS + `" target="_blank" rel="noreferrer">
          <div class="ac-top">
            <span class="ac-icon cyan">🛡️</span>
            <span class="ac-badge cyan">Port ` + adminTLS + `</span>
          </div>
          <div class="ac-title" data-tr="Doğrudan Panel HTTPS" data-en="Direct Panel HTTPS">Direct Panel HTTPS</div>
          <div class="ac-url">https://%s:` + adminTLS + `</div>
          <div class="ac-desc" data-tr="Web sunucusundan bağımsız doğrudan TLS panel portu." data-en="Direct Go TLS listener independent of the active web server.">Direct Go TLS listener independent of the active web server.</div>
        </a>`, safeHost, safeHost, safeHost, safeHost)
	}

	ipDisplay := safeIP
	if ipDisplay == "" {
		ipDisplay = "SERVER_IP"
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>VeloPanel — High-Performance Linux Hosting Control Panel</title>
  <style>
    :root{
      --bg:#070b14;--surface:#0e1525;--surface-2:#121b2e;--border:#1e2b45;
      --text:#e2e8f0;--muted:#94a3b8;--emerald:#10b981;--cyan:#06b6d4;--indigo:#6366f1;
    }
    *{box-sizing:border-box}
    body{
      margin:0;min-height:100vh;background:
        radial-gradient(900px 480px at 15%% -10%%, rgba(16,185,129,.16), transparent 60%%),
        radial-gradient(800px 460px at 90%% 0%%, rgba(6,182,212,.14), transparent 55%%),
        var(--bg);
      color:var(--text);font-family:system-ui,-apple-system,Segoe UI,Roboto,Inter,sans-serif;
      line-height:1.55;padding:24px 18px 48px;
    }
    .wrap{max-width:1040px;margin:0 auto}
    .topbar{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:32px;flex-wrap:wrap}
    .brand{display:flex;align-items:center;gap:12px;text-decoration:none;color:#fff}
    .logo{
      width:40px;height:40px;border-radius:12px;display:flex;align-items:center;justify-content:center;
      background:linear-gradient(135deg,#34d399,#06b6d4);color:#06111e;font-weight:900;font-size:20px;
      box-shadow:0 10px 28px rgba(16,185,129,.3);
    }
    .brand-text strong{display:block;font-size:17px;letter-spacing:-.02em}
    .brand-text span{display:block;font-size:11px;color:var(--muted)}
    .top-actions{display:flex;align-items:center;gap:10px}
    .lang-btn{
      background:var(--surface);border:1px solid var(--border);color:var(--text);
      padding:7px 12px;border-radius:10px;font-size:12px;font-weight:600;cursor:pointer;transition:.15s;
    }
    .lang-btn:hover{border-color:rgba(16,185,129,.5);color:#fff}
    .gh-btn{
      display:inline-flex;align-items:center;gap:6px;text-decoration:none;
      background:var(--surface);border:1px solid var(--border);color:#cbd5e1;
      padding:7px 13px;border-radius:10px;font-size:12px;font-weight:600;transition:.15s;
    }
    .gh-btn:hover{border-color:rgba(6,182,212,.5);color:#fff}

    .hero{
      background:linear-gradient(180deg, rgba(16,24,42,.92), rgba(11,17,30,.96));
      border:1px solid var(--border);border-radius:22px;padding:36px 32px;margin-bottom:26px;
      box-shadow:0 24px 60px rgba(0,0,0,.42);position:relative;overflow:hidden;
    }
    .pill{
      display:inline-flex;align-items:center;gap:8px;padding:5px 13px;border-radius:999px;
      background:rgba(16,185,129,.12);border:1px solid rgba(16,185,129,.32);color:#34d399;
      font-size:12px;font-weight:600;margin-bottom:14px;
    }
    .dot{width:7px;height:7px;border-radius:50%%;background:#34d399;box-shadow:0 0 10px #34d399}
    h1{
      margin:0 0 12px;font-size:clamp(26px,4vw,38px);line-height:1.15;letter-spacing:-.03em;
      background:linear-gradient(90deg,#ffffff 0%%,#a7f3d0 55%%,#67e8f9 100%%);
      -webkit-background-clip:text;-webkit-text-fill-color:transparent;
    }
    .subtitle{margin:0 0 22px;color:var(--muted);font-size:15px;max-width:700px}
    .hero-cta{display:flex;flex-wrap:wrap;gap:12px;align-items:center}
    .btn-primary{
      display:inline-flex;align-items:center;gap:8px;text-decoration:none;
      background:linear-gradient(135deg,#10b981,#06b6d4);color:#04121b;font-weight:700;
      font-size:14px;padding:12px 22px;border-radius:12px;box-shadow:0 12px 30px rgba(16,185,129,.28);
      transition:transform .15s,filter .15s;
    }
    .btn-primary:hover{transform:translateY(-1px);filter:brightness(1.07)}
    .btn-secondary{
      display:inline-flex;align-items:center;gap:8px;text-decoration:none;
      background:var(--surface-2);border:1px solid var(--border);color:#e2e8f0;font-weight:600;
      font-size:14px;padding:12px 20px;border-radius:12px;transition:.15s;
    }
    .btn-secondary:hover{border-color:rgba(16,185,129,.5);color:#fff}

    .section-title{
      display:flex;align-items:center;justify-content:space-between;gap:10px;
      margin:28px 0 14px;
    }
    .section-title h2{margin:0;font-size:16px;font-weight:700;color:#fff;letter-spacing:-.01em}
    .section-title span{font-size:12px;color:var(--muted);font-family:ui-monospace,SFMono-Regular,Menlo,monospace}

    .access-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(235px,1fr));gap:14px}
    .access-card{
      display:block;text-decoration:none;color:inherit;
      background:var(--surface);border:1px solid var(--border);border-radius:16px;padding:18px;
      transition:border-color .15s,transform .15s,background .15s;
    }
    .access-card:hover{border-color:rgba(16,185,129,.5);background:var(--surface-2);transform:translateY(-2px)}
    .access-card.highlight{border-color:rgba(16,185,129,.45);background:linear-gradient(180deg,rgba(16,185,129,.08),var(--surface))}
    .ac-top{display:flex;align-items:center;justify-content:space-between;margin-bottom:12px}
    .ac-icon{
      width:34px;height:34px;border-radius:10px;display:inline-flex;align-items:center;justify-content:center;
      font-size:16px;background:rgba(148,163,184,.12);
    }
    .ac-icon.emerald{background:rgba(16,185,129,.16)}
    .ac-icon.cyan{background:rgba(6,182,212,.16)}
    .ac-icon.indigo{background:rgba(99,102,241,.18)}
    .ac-icon.amber{background:rgba(245,158,11,.16)}
    .ac-badge{
      font-size:11px;font-weight:600;padding:3px 9px;border-radius:999px;
      background:#162035;color:#cbd5e1;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;
    }
    .ac-badge.emerald{background:rgba(16,185,129,.16);color:#6ee7b7}
    .ac-badge.cyan{background:rgba(6,182,212,.16);color:#67e8f9}
    .ac-title{font-size:14px;font-weight:700;color:#fff;margin-bottom:4px}
    .ac-url{
      font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;color:#34d399;
      margin-bottom:8px;word-break:break-all;
    }
    .ac-desc{font-size:12px;color:var(--muted)}

    .feat-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(235px,1fr));gap:14px}
    .feat{
      background:var(--surface);border:1px solid var(--border);border-radius:16px;padding:18px;
    }
    .feat h3{margin:0 0 6px;font-size:14px;color:#fff;display:flex;align-items:center;gap:8px}
    .feat p{margin:0;font-size:12.5px;color:var(--muted)}

    .footer{
      margin-top:34px;padding-top:18px;border-top:1px solid var(--border);
      display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:10px;
      font-size:12px;color:#64748b;
    }
    .footer a{color:#94a3b8;text-decoration:none}
    .footer a:hover{color:#34d399}
    @media (max-width:600px){.hero{padding:24px 20px}}
  </style>
</head>
<body>
  <div class="wrap">
    <div class="topbar">
      <a class="brand" href="https://github.com/dangerover/velopanel" target="_blank" rel="noreferrer">
        <div class="logo">⚡</div>
        <div class="brand-text">
          <strong>VeloPanel</strong>
          <span data-tr="Modern Linux PHP Hosting Kontrol Paneli" data-en="Modern Linux PHP Hosting Control Panel">Modern Linux PHP Hosting Control Panel</span>
        </div>
      </a>
      <div class="top-actions">
        <button id="langToggle" class="lang-btn" type="button">TR / EN</button>
        <a class="gh-btn" href="https://github.com/dangerover/velopanel" target="_blank" rel="noreferrer">
          ★ GitHub
        </a>
      </div>
    </div>

    <section class="hero">
      <div class="pill">
        <span class="dot"></span>
        <span data-tr="Sunucu Aktif • VeloPanel ile Güçlendirildi" data-en="Server Online • Powered by VeloPanel">Server Online • Powered by VeloPanel</span>
      </div>
      <h1 data-tr="Ultra Hızlı, Tek Binary Linux Hosting Kontrol Paneli" data-en="Ultra-Fast, Single-Binary Linux Hosting Control Panel">
        Ultra-Fast, Single-Binary Linux Hosting Control Panel
      </h1>
      <p class="subtitle" data-tr="Bu IP adresine doğrudan bağlı bir web sitesi bulunmamaktadır. Aşağıdaki güvenli erişim bağlantılarından VeloPanel yönetici veya müşteri paneline giriş yapabilir, açık kaynak VeloPanel projesini kendi sunucunuzda tek komutla kurabilirsiniz." data-en="No hosted website is bound directly to this IP address. Sign in to the VeloPanel Admin or Customer Control Panel using the access methods below, or deploy open-source VeloPanel on your own server with one command.">
        No hosted website is bound directly to this IP address. Sign in to the VeloPanel Admin or Customer Control Panel using the access methods below, or deploy open-source VeloPanel on your own server with one command.
      </p>
      <div class="hero-cta">
        <a id="primaryPanelBtn" class="btn-primary" href="http://%s:` + adminPort + `">
          ⚡ <span data-tr="Kontrol Paneline Giriş Yap" data-en="Open Control Panel">Open Control Panel</span> →
        </a>
        <a class="btn-secondary" href="https://github.com/dangerover/velopanel" target="_blank" rel="noreferrer">
          <span data-tr="VeloPanel'i Keşfet (Ücretsiz & Açık Kaynak)" data-en="Explore VeloPanel (Free & Open Source)">Explore VeloPanel (Free &amp; Open Source)</span>
        </a>
      </div>
    </section>

    <div class="section-title">
      <h2 data-tr="Panel & Servis Giriş Yöntemleri" data-en="Control Panel & Service Login Methods">Control Panel &amp; Service Login Methods</h2>
      <span id="hostTag">%s</span>
    </div>

    <div class="access-grid">%s
      <a id="cardPanelHttp" class="access-card" href="http://%s:` + adminPort + `">
        <div class="ac-top">
          <span class="ac-icon emerald">⚡</span>
          <span class="ac-badge emerald">Port ` + adminPort + ` / ` + adminTLS + `</span>
        </div>
        <div class="ac-title" data-tr="VeloPanel — Yönetim Paneli" data-en="VeloPanel — Admin Panel">VeloPanel — Admin Panel</div>
        <div id="urlPanelHttp" class="ac-url">http://%s:` + adminPort + `</div>
        <div class="ac-desc" data-tr="Root yönetici için tam sunucu ve tüm domain yönetim paneli." data-en="Full server and all-domain management portal for Root Admin.">Full server and all-domain management portal for Root Admin.</div>
      </a>

      <a id="cardHostingHttp" class="access-card highlight" href="http://%s:` + hostingPort + `">
        <div class="ac-top">
          <span class="ac-icon cyan">🧩</span>
          <span class="ac-badge cyan">Port ` + hostingPort + ` / ` + hostingTLS + `</span>
        </div>
        <div class="ac-title" data-tr="VeloHost — Hosting Paneli" data-en="VeloHost — Hosting Panel">VeloHost — Hosting Panel</div>
        <div id="urlHostingHttp" class="ac-url">http://%s:` + hostingPort + `</div>
        <div class="ac-desc" data-tr="Müşteri hosting hesapları ve domain araçları için özel ` + hostingPort + ` (HTTP) / ` + hostingTLS + ` (HTTPS) portu." data-en="Dedicated port ` + hostingPort + ` (HTTP) / ` + hostingTLS + ` (HTTPS) for hosting accounts and domain tools.">Dedicated port ` + hostingPort + ` (HTTP) / ` + hostingTLS + ` (HTTPS) for hosting accounts and domain tools.</div>
      </a>

      <a id="cardPma" class="access-card" href="http://%s:8081" target="_blank" rel="noreferrer">
        <div class="ac-top">
          <span class="ac-icon indigo">🗄️</span>
          <span class="ac-badge">Port 8081</span>
        </div>
        <div class="ac-title">phpMyAdmin (MariaDB)</div>
        <div id="urlPma" class="ac-url">http://%s:8081</div>
        <div class="ac-desc" data-tr="MySQL / MariaDB veritabanı kullanıcı bilgilerinizle web erişimi." data-en="Web database management with your MariaDB/MySQL credentials.">Web database management with your MariaDB/MySQL credentials.</div>
      </a>

      <div class="access-card" style="cursor:default">
        <div class="ac-top">
          <span class="ac-icon cyan">📁</span>
          <span class="ac-badge cyan">FTP / FTPS :21</span>
        </div>
        <div class="ac-title" data-tr="FTP / FTPS Dosya Erişimi" data-en="FTP / FTPS File Access">FTP / FTPS File Access</div>
        <div id="urlFtp" class="ac-url">ftps://%s:21</div>
        <div class="ac-desc" data-tr="Site kullanıcı şifrenizle FileZilla / WinSCP üzerinden Explicit TLS (Pasif 30000–30500)." data-en="Connect via FileZilla / WinSCP using Explicit TLS (Passive 30000–30500) and your site credentials.">Connect via FileZilla / WinSCP using Explicit TLS (Passive 30000–30500) and your site credentials.</div>
      </div>

      <div class="access-card" style="cursor:default">
        <div class="ac-top">
          <span class="ac-icon amber">🌐</span>
          <span class="ac-badge">BIND9 :53</span>
        </div>
        <div class="ac-title" data-tr="Site Yayınlama / DNS" data-en="Website Hosting / DNS">Website Hosting / DNS</div>
        <div class="ac-url">A → %s</div>
        <div class="ac-desc" data-tr="Alan adınızı bu sunucu IP'sine yönlendirip panelden eklediğinizde siteniz anında yayına girer." data-en="Point your domain's A record to this IP and add it in VeloPanel to go live with AutoSSL.">Point your domain's A record to this IP and add it in VeloPanel to go live with AutoSSL.</div>
      </div>
    </div>

    <div class="section-title">
      <h2 data-tr="Neden VeloPanel?" data-en="Why VeloPanel?">Why VeloPanel?</h2>
      <span>Go + React • Open Source</span>
    </div>

    <div class="feat-grid">
      <div class="feat">
        <h3>🚀 <span data-tr="Üçlü Web Sunucu Motoru" data-en="Triple Web Server Engine">Triple Web Server Engine</span></h3>
        <p data-tr="Nginx, OpenLiteSpeed (Ücretsiz) ve LiteSpeed Enterprise arasında tek tıkla geçiş; HTTP/3 QUIC ve LSCache hızlandırma." data-en="Switch seamlessly between Nginx, OpenLiteSpeed (Free), and LiteSpeed Enterprise with HTTP/3 QUIC and LSCache.">Switch seamlessly between Nginx, OpenLiteSpeed (Free), and LiteSpeed Enterprise with HTTP/3 QUIC and LSCache.</p>
      </div>
      <div class="feat">
        <h3>🐘 <span data-tr="Multi-PHP 7.4 – 8.6 & WordPress" data-en="Multi-PHP 7.4 – 8.6 & WordPress">Multi-PHP 7.4 – 8.6 &amp; WordPress</span></h3>
        <p data-tr="Her site için bağımsız PHP sürümü, php.ini ayarı, 1-tık WordPress kurulumu ve yerleşik kod editörlü Dosya Yöneticisi." data-en="Per-site PHP version switching, php.ini tuning, 1-click WordPress installer, and built-in File Manager with code editor.">Per-site PHP version switching, php.ini tuning, 1-click WordPress installer, and built-in File Manager with code editor.</p>
      </div>
      <div class="feat">
        <h3>🔒 <span data-tr="AutoSSL & Güvenlik Merkezi" data-en="AutoSSL & Security Center">AutoSSL &amp; Security Center</span></h3>
        <p data-tr="Günlük otomatik Let's Encrypt SSL, Hostname SSL, UFW Güvenlik Duvarı, Fail2ban, Kernel Sysctl ve Brute-Force koruması." data-en="Daily Let's Encrypt AutoSSL, Hostname SSL, UFW Firewall, Fail2ban jails, Kernel Sysctl hardening, and Brute-Force protection.">Daily Let's Encrypt AutoSSL, Hostname SSL, UFW Firewall, Fail2ban jails, Kernel Sysctl hardening, and Brute-Force protection.</p>
      </div>
      <div class="feat">
        <h3>💾 <span data-tr="Yedekleme, BIND9 DNS & Müşteri Paneli" data-en="Backups, BIND9 DNS & Customer Panel">Backups, BIND9 DNS &amp; Customer Panel</span></h3>
        <p data-tr="Zamanlanmış tam/site yedekleme & geri yükleme, yetkili BIND9 DNS yönetimi ve rol tabanlı müşteri panel hesapları." data-en="Scheduled site & full server backups with 1-click restore, authoritative BIND9 DNS zones, and RBAC customer panel accounts.">Scheduled site &amp; full server backups with 1-click restore, authoritative BIND9 DNS zones, and RBAC customer panel accounts.</p>
      </div>
    </div>

    <footer class="footer">
      <span data-tr="VeloPanel — Sıfır şişkinlik, maksimum hızda Linux sunucu kontrol paneli." data-en="VeloPanel — Zero-bloat, ultra-fast Linux hosting control panel.">VeloPanel — Zero-bloat, ultra-fast Linux hosting control panel.</span>
      <div>
        <a href="https://github.com/dangerover/velopanel" target="_blank" rel="noreferrer">github.com/dangerover/velopanel</a>
      </div>
    </footer>
  </div>

  <script>
    (function(){
      var host = window.location.hostname || %q;
      var boundDomain = %q;
      var boundSSL = %t;
      if (host) {
        var httpUrl = 'http://' + host + ':` + adminPort + `';
        var hostingUrl = (window.location.protocol === 'https:') ? ('https://' + host + ':` + hostingTLS + `') : ('http://' + host + ':` + hostingPort + `');
        var pmaUrl = 'http://' + host + ':8081';
        document.getElementById('cardPanelHttp').href = httpUrl;
        document.getElementById('urlPanelHttp').textContent = httpUrl;
        var hc = document.getElementById('cardHostingHttp');
        if (hc) {
          hc.href = hostingUrl;
          document.getElementById('urlHostingHttp').textContent = hostingUrl;
        }
        document.getElementById('cardPma').href = pmaUrl;
        document.getElementById('urlPma').textContent = pmaUrl;
        document.getElementById('urlFtp').textContent = 'ftps://' + host + ':21';
        document.getElementById('hostTag').textContent = host;
        var primary = document.getElementById('primaryPanelBtn');
        primary.href = (boundDomain && boundSSL) ? ('https://' + boundDomain) : httpUrl;
      }

      var lang = (localStorage.getItem('velopanel_lang') || ((navigator.language || '').toLowerCase().indexOf('tr') === 0 ? 'tr' : 'en'));
      function applyLang(l) {
        lang = l;
        document.documentElement.lang = l;
        document.querySelectorAll('[data-tr][data-en]').forEach(function(el){
          el.textContent = el.getAttribute(l === 'tr' ? 'data-tr' : 'data-en');
        });
        document.getElementById('langToggle').textContent = l === 'tr' ? '🇬🇧 English' : '🇹🇷 Türkçe';
      }
      document.getElementById('langToggle').addEventListener('click', function(){
        var next = lang === 'tr' ? 'en' : 'tr';
        try { localStorage.setItem('velopanel_lang', next); } catch(e){}
        applyLang(next);
      });
      applyLang(lang);
    })();
  </script>
</body>
</html>
`, ipDisplay, ipDisplay, hostnameCard, ipDisplay, ipDisplay, ipDisplay, ipDisplay, ipDisplay, ipDisplay, ipDisplay, ipDisplay, ipDisplay, safeHost, hCfg.SSLEnabled)
}

// ensureDefaultVHostAssets prepares the fallback landing page and self-signed TLS certificate
// used by the default catch-all virtual host across LiteSpeed Enterprise, OpenLiteSpeed, and Nginx.
func (d *LinuxDriver) ensureDefaultVHostAssets() error {
	if err := os.MkdirAll(defaultVHostRoot, 0755); err != nil {
		return err
	}
	indexPath := filepath.Join(defaultVHostRoot, "index.html")
	htmlContent := RenderDefaultLandingHTML(d.GetServerPublicIP(), d.getHostnameConfig())
	_ = os.WriteFile(indexPath, []byte(htmlContent), 0644)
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
		oldMaster, _ := os.ReadFile(olsMasterConf)
		defPath := filepath.Join(olsVHostsDir, defaultOLSVHostName, "vhconf.conf")
		if _, err := os.Stat(defPath); os.IsNotExist(err) {
			olsChanged = true
		}
		_ = d.SyncOpenLiteSpeedSites(sites, false)
		newMaster, _ := os.ReadFile(olsMasterConf)
		if !bytes.Equal(oldMaster, newMaster) {
			olsChanged = true
		}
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
