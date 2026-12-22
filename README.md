# VeloPanel — Fast, Lightweight PHP Hosting Control Panel

> **1.1.0-beta.1** · [Yeni özellikler ve kurulum notları](docs/hosting-suite.tr.md)
>
> This branch adds plans, delegated site access, optional dedicated Nginx pools, MFA, revocable sessions, alerts, site tools, cPanel file and MariaDB migration, reseller accounts, fleet operations and a WHMCS module. Validate on a disposable Linux host first. Existing sites keep their runtime users. FTP credentials are independent. Backup and restore behavior is unchanged.

**VeloPanel** is a modern, ultra-fast, single-binary **cPanel / WHM alternative** purpose-built for PHP applications (WordPress, Laravel, CodeIgniter, and custom PHP scripts). Powered by a **Go backend** with an embedded **React + TypeScript** UI, VeloPanel consumes **~2–8 MB RAM** at idle while providing full Linux server automation.

![VeloPanel Dashboard & Server Information](docs/screenshots/01-dashboard.png)

---

## Screenshots

| Overview & Server Hardware Info | Live Resource & Network Traffic Monitor |
| :---: | :---: |
| [![Overview & Server Information](docs/screenshots/01-dashboard.png)](docs/screenshots/01-dashboard.png) | [![Live Resource & Network Traffic Monitor](docs/screenshots/02-live-monitor.png)](docs/screenshots/02-live-monitor.png) |
| **Sites & Domains (Multi-PHP & HTTPS)** | **Triple Web Server Engine (Nginx · OpenLiteSpeed · Enterprise)** |
| [![Sites & Domains](docs/screenshots/03-sites.png)](docs/screenshots/03-sites.png) | [![Triple Web Server Engine](docs/screenshots/04-webserver-litespeed.png)](docs/screenshots/04-webserver-litespeed.png) |
| **DNS Manager (Authoritative BIND9)** | **Security Center (UFW · Fail2ban · Hardening Audit)** |
| [![DNS Manager](docs/screenshots/06-dns-manager.png)](docs/screenshots/06-dns-manager.png) | [![Security Center](docs/screenshots/07-security-center.png)](docs/screenshots/07-security-center.png) |

### Backup & Restore Manager — Weekly Cadence & Remote SSH Off-Site Sync
[![Backup & Restore Manager with Remote SSH Off-Site Backup](docs/screenshots/05-backups-ssh.png)](docs/screenshots/05-backups-ssh.png)

---

## Key Features

- **Single-Binary Go Architecture:** ~7 MB static binary with embedded frontend assets, systemd integration, and near-zero memory footprint.
- **Triple Web Server Engine (Nginx + OpenLiteSpeed + LiteSpeed Enterprise):**
  - **Nginx + PHP-FPM** (open-source, ultra-lightweight default)
  - **OpenLiteSpeed (Free / Open-Source):** Isolated side-by-side install (`/usr/local/ols`, WebAdmin `:7081`), free **LSCache**, **HTTP/3 QUIC**, **LSPHP (LSAPI)**, `.htaccess` rewrite support, and zero license required.
  - **LiteSpeed Web Server Enterprise (Paid License / 15-Day Official Trial):** One-click non-interactive installer, serial license management (`lshttpd -r` / `-V` / `-m`), **100% Apache `.htaccess` compatibility**, **LSPHP**, **LSCache**, **HTTP/3 QUIC**, WebAdmin `:7080`, and one-click switching between all three web engines.
- **Multi-PHP (7.4, 8.1, 8.2, 8.3, 8.4, 8.5, 8.6):** Install any PHP version with one click (FPM + LSPHP), switch any site's PHP version on the fly, and tune per-version `php.ini` limits (`memory_limit`, `upload_max_filesize`, `post_max_size`, `max_execution_time`, `max_input_vars`, `display_errors`).
- **Linux OS, Kernel & Stack Updates:** Check and apply Ubuntu/Debian OS security updates, Linux kernel upgrades (with automatic `/var/run/reboot-required` detection and one-click safe reboot/shutdown), Multi-PHP/LSPHP, MariaDB, phpMyAdmin, LiteSpeed, and Nginx updates from the UI.
- **Object Cache (Redis & Memcached):** One-click install, start/stop/restart, flush cache, memory limit & password config, live hit-rate/memory telemetry, and automatic `php*-redis` / `php*-memcached` extension sync.
- **PostgreSQL & MariaDB Databases:** Unified Database Manager supporting both MariaDB (with phpMyAdmin) and PostgreSQL (one-click install, `php*-pgsql`, DB/role CRUD, password reset, and `pg_dump` SQL exports).
- **Email Server (Postfix + Dovecot + OpenDKIM):** One-click mail server installer with IMAP/POP3/SMTP/Submission/SMTPS TLS, mailbox & forwarder CRUD, automatic 2048-bit DKIM keygen, 1-click MX/SPF/DKIM/DMARC BIND9 DNS sync, and Fail2ban mail jails.
- **Node.js Application Manager (Next.js, Express, NestJS, Nuxt):** Create and manage Node.js apps directly from VeloPanel with automatic loopback port allocation (`3000+`), hardened per-site `systemd` services (`www-data`, auto-restart on boot), Start/Stop/Restart controls, one-click `npm install` / `npm ci` / `npm run build` / `npm prune`, `.env` environment variable editor, live `journalctl` stdout/stderr console logs, and automatic **Reverse Proxy + WebSocket + AutoSSL** across Nginx, OpenLiteSpeed, and LiteSpeed Enterprise.
- **Auto-Adaptive Light & Dark Theme:** Automatically follows the OS `prefers-color-scheme` setting with a zero-FOUC 3-way **Auto / Light / Dark** switcher across Login, Admin Sidebar, Customer Panel, and Settings.
- **AutoSSL (Daily Automated Let's Encrypt):** Runs daily on a configurable schedule (`03:15` default) with `certbot.timer` + automatic LiteSpeed/Nginx reload hooks. Automatically renews expiring certificates and issues free HTTPS + Force-HTTPS once a domain's DNS `A` record points to the server.
- **DNS Manager (BIND9 Authoritative Server):** One-click hardened BIND9 installation (open recursion disabled, response rate-limiting, `allow-transfer { none; }`), full DNS Zone & Record CRUD (`A`, `AAAA`, `CNAME`, `MX`, `TXT`, `NS`, `SRV`, `CAA`), auto-generated default zone templates (SOA, NS1/NS2, A, MX, SPF, DMARC), pre-reload `named-checkzone` / `named-checkconf` validation, and built-in live `dig` lookup (`127.0.0.1`, `1.1.1.1`, `8.8.8.8`).
- **Backup & Restore Manager (Local + Remote SSH Off-Site):** Fast single-pass `.tar.gz` archiving (`pigz -1` / `gzip -1`) for individual sites or Full Server snapshots, safe one-click restore (with tar traversal protection and `www-data` ownership repair), configurable **1×–7× backups per week** with interactive weekday selection, **Remote SSH Off-Site Backup** (password or SSH private key, live connection test, atomic upload + byte-size verification, and automatic post-upload pruning of previous remote backups), plus live per-site progress bar, streaming logs, and Stop control.
- **Server Information & Hostname SSL:** Real-time CPU model/cores/frequency/cache/load average, RAM & Swap breakdown, kernel/virtualization/filesystem details on the Dashboard, plus dedicated **Panel Hostname Domain** binding with Let's Encrypt HTTPS (`:443` / `:8443`) and branded catch-all landing page on raw server IP.
- **Security Center & Hardening:** Built-in security audit score (0–100), **UFW Firewall Manager** (add/delete Allow/Deny/Limit rules with SSH `:22` & Panel `:8080` lockout protection), **Fail2ban** intrusion prevention (`sshd` & `pure-ftpd` jails + live IP ban/unban), one-click kernel `sysctl` + `unattended-upgrades` hardening, plus VeloPanel HTTP/Auth hardening (**CSP**, **CSRF Origin guard**, **brute-force 15-min lockout**, constant-time login, and automatic session invalidation on password change).
- **Bilingual UI (English & Turkish):** Instant `TR | EN` language switcher available on the login screen, admin sidebar, settings, and customer panel (persisted in `localStorage`).
- **Multi-Tenant Customer Panel (RBAC):** Separate **Root/Admin (WHM)** and **Site Customer (cPanel)** views on the same login URL. Grant per-site permissions (`Files`, `Databases`, `FTP`, `DNS`, `Backups`, `Crons, Node.js, Mail`, `SSL`, `PHP`, `Logs`, optional `VHost Config`) enforced server-side on every API route.
- **Pure-FTPd (FTP / Explicit FTPS):** Virtual user accounts (`PureDB`) mapped to `www-data:www-data` with per-site Chroot jailing, TLS encryption, and passive port range (`30000–30500`). Create FTP/FTPS credentials separately in the FTP manager.
- **MySQL / MariaDB + phpMyAdmin (`:8081`):** Create databases and users from both Admin and Customer panels, reset existing MySQL user passwords, download one-click `.sql` dumps (`mariadb-dump`), assign databases to sites, and launch phpMyAdmin seamlessly on both Nginx and LiteSpeed.
- **Web File Manager & Presets:** In-browser code editor, file/folder creation, `.zip` upload & safe extraction, `www-data` permission repair, script presets (General PHP, WordPress, Laravel `/public`, MVC, Static), and one-click WordPress installation.
- **Cron Job Manager (Root & Site-Scoped):** Atomic `/etc/cron.d/velopanel` sync with Laravel Scheduler, WordPress WP-Cron, PHP script, and cURL templates, instant "Run Now" testing, and per-job log viewer.
- **Live Resource & Network Traffic Monitor:** Real-time 2-second **Download (RX) / Upload (TX)** speed graph (`/proc/net/dev`), per-interface totals, per-software CPU/RAM breakdown (LiteSpeed, MariaDB, LSPHP, PHP-FPM, VeloPanel, etc.), and sortable Top Processes (PID) table.
- **System & Stack Update Center:** Tracks available updates for Multi-PHP/LSPHP, MariaDB, phpMyAdmin, LiteSpeed Enterprise (`lsup.sh`), and Nginx with one-click upgrades and live log output.

---

## Requirements

- **Recommended OS:** Clean **Ubuntu 24.04 LTS (64-bit)** (Debian 12 also supported)
- **Hardware:** 1–2+ vCPU, 2 GB+ RAM, 20 GB+ SSD
- **Access:** `root` or `sudo` privileges

---

## Quick Installation (Ubuntu 24.04 LTS)

Run the following commands as `root` on a fresh Ubuntu 24.04 server:

```bash
git clone --branch feature/hosting-suite https://github.com/dangerover/velopanel.git /opt/velopanel-src
cd /opt/velopanel-src
sudo bash scripts/install-ubuntu.sh
```

After installation completes:
- **VeloPanel (Admin & Customer Login):** `http://<SERVER_IP>:8080`
- **phpMyAdmin:** `http://<SERVER_IP>:8081`
- **FTP / FTPS (FileZilla / WinSCP):** `<SERVER_IP>:21`
- **Initial Admin Credentials:** Printed at the end of installation and saved to `/var/lib/velopanel/initial-credentials.txt`.

### Switching to OpenLiteSpeed or LiteSpeed Enterprise
1. Log in to VeloPanel as `admin` and open **Web Sunucusu / LiteSpeed** from the sidebar.
2. **OpenLiteSpeed (Free):** Click **Install OpenLiteSpeed** (isolated in `/usr/local/ols`, WebAdmin `:7081`), then switch to OpenLiteSpeed with one click.
3. **LiteSpeed Enterprise (Paid / 15-Day Trial):** Enter your Enterprise Serial Key (or click **15-Day Trial**), set a WebAdmin password (`:7080`), and switch engines with one click. All existing sites, SSL certificates, and phpMyAdmin (`:8081`) sync automatically across all three engines.

---

## Local Development / Demo Mode (Docker)

Test VeloPanel locally on Windows, macOS, or Linux in **Mock Mode** without a VPS:

```bash
docker compose up --build
```

Open `http://localhost:8080` and sign in with `admin` / `admin1234`.

---

## Network Ports (Auto-Configured in UFW)

| Port | Protocol | Service |
| --- | --- | --- |
| `80` / `443` | TCP | HTTP / HTTPS (Nginx, OpenLiteSpeed & LiteSpeed Enterprise) |
| `443` | UDP | HTTP/3 QUIC (OpenLiteSpeed & LiteSpeed Enterprise) |
| `53` | TCP / UDP | BIND9 Authoritative DNS Server |
| `8080` | TCP | VeloPanel Web UI & API |
| `8081` | TCP | phpMyAdmin |
| `7080` | TCP | LiteSpeed Enterprise WebAdmin Console |
| `7081` | TCP | OpenLiteSpeed WebAdmin Console |
| `21` | TCP | Pure-FTPd (FTP / Explicit FTPS) |
| `30000–30500` | TCP | Pure-FTPd Passive Port Range |

---

## Environment Variables

Configurable via `/etc/systemd/system/velopanel.service`:

| Variable | Default | Description |
| --- | --- | --- |
| `VELOPANEL_MODE` | `linux` (when root) / `mock` | Execution driver (`linux` or `mock`) |
| `VELOPANEL_ADDR` | `:8080` | Listen host and port |
| `VELOPANEL_DATA_DIR` | `/var/lib/velopanel` | State (`state.json`) and session secret directory |
| `VELOPANEL_WWW_ROOT` | `/var/www` | Web root parent directory for hosted sites |
| `VELOPANEL_ADMIN_USER` | `admin` | Initial admin username |
| `VELOPANEL_ADMIN_PASS` | *(auto-generated)* | Initial admin password |

---

## Service Management & Upgrading

```bash
# Check status and follow logs
systemctl status velopanel
journalctl -u velopanel -f

# Pull latest changes and rebuild single binary
cd /opt/velopanel-src
git pull
cd web && npm install && npm run build
cd .. && CGO_ENABLED=0 go build -ldflags="-s -w" -o /usr/local/bin/velopanel.new .
mv /usr/local/bin/velopanel.new /usr/local/bin/velopanel
systemctl restart velopanel
```

---

## Security Recommendations

1. Change the initial admin password immediately from **Settings** and delete `/var/lib/velopanel/initial-credentials.txt`.
2. Use SSH key authentication and disable root password login in `/etc/ssh/sshd_config`.
3. Create restricted **Site Panel Users** for individual sites instead of sharing the root admin login.

---

## License

Released under the [MIT License](LICENSE).
