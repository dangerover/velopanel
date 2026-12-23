# VeloPanel

**A self-hosted Linux hosting control panel for PHP, WordPress, Laravel and Node.js.** VeloPanel gives administrators one place to manage servers, hosting plans and customer access. Customers use **VeloHost** to manage their own sites. Both interfaces run from a single Go binary with an embedded React and TypeScript frontend, available in English and Turkish.

**1.1.0-beta.1**  ·  [What's new](#whats-new-in-110-beta1)  ·  [Screenshots](#screenshots)  ·  [Run a demo](#run-a-local-demo)  ·  [Install](#install-on-ubuntu)  ·  [Full setup guide](docs/hosting-suite.tr.md)

[![VeloPanel Sites and Domains showing six demo sites, their PHP versions, HTTPS status and links to VeloHost](docs/screenshots/sites.jpg)](docs/screenshots/sites.jpg)

## What's new in 1.1.0-beta.1

- **Hosting plans and resellers.** Set allowances for each site, assign additional owners and let resellers manage customer accounts on the sites you assign to them. [Set up a plan](docs/hosting-suite.tr.md#customers-and-resellers)
- **Dedicated Nginx sites.** Give a new site its own Linux user and PHP-FPM pool or Node.js service. Apply CPU and memory limits with systemd. Disk and inode enforcement requires filesystem quotas. [Configure resource limits](docs/hosting-suite.tr.md#nginx-and-linux-resource-limits)
- **Service controls.** Select the gear next to a service to open its settings. A PHP-FPM row opens that PHP version, and PostgreSQL opens its own database tab. The web server page shows which engine is selected and whether it is running.
- **Account security.** Set up two-factor authentication, save recovery codes and revoke individual sessions in **Settings → Password & Security**. Review administrative changes in **Security Center**. [Manage sign-in and sessions](docs/hosting-suite.tr.md#sign-in-and-sessions)
- **Application tools.** Manage WordPress plugins, run Laravel queue workers, deploy a public Git repository or copy a site to staging. The cPanel importer handles web files and MariaDB data. Email and DNS require separate migration. [Explore application tools](docs/hosting-suite.tr.md#application-tools)
- **Monitoring and billing.** Monitor multiple servers, receive alerts by email, Telegram or webhook, and connect the [WHMCS module](integrations/whmcs/velopanel). [Configure integrations](docs/hosting-suite.tr.md#notifications-and-integrations)

> [!IMPORTANT]
> This is a beta. Test upgrades on a separate Linux host first. Existing sites keep their runtime users. Dedicated site accounts require Nginx and prevent switching to LiteSpeed while those accounts are assigned to sites.

## Screenshots

These screenshots show the English interface in mock mode with sample sites and simulated metrics. Select an image to open it at full size.

| VeloHost · Site tools | VeloPanel · Plans and resellers |
| :---: | :---: |
| [![VeloHost file, database, DNS and SSL tools for a WordPress site](docs/screenshots/velohost.jpg)](docs/screenshots/velohost.jpg) | [![Studio hosting plan with per-site limits and usage](docs/screenshots/plans.jpg)](docs/screenshots/plans.jpg) |
| **Server overview** | **Live resource monitor** |
| [![Site totals, certificates, database count and hardware usage](docs/screenshots/overview.jpg)](docs/screenshots/overview.jpg) | [![Download and upload graph, network interfaces and resource usage by application](docs/screenshots/live-monitor.jpg)](docs/screenshots/live-monitor.jpg) |
| **Services and recent activity** | **Web server selection** |
| [![Service health, settings shortcuts and restart controls](docs/screenshots/services.jpg)](docs/screenshots/services.jpg) | [![Nginx, OpenLiteSpeed and LiteSpeed Enterprise selection and running status](docs/screenshots/web-server.jpg)](docs/screenshots/web-server.jpg) |
| **Panel settings** | **Security Center** |
| [![Hostname and panel SSL settings alongside account, appearance and power controls](docs/screenshots/settings.jpg)](docs/screenshots/settings.jpg) | [![Security checks, Fail2ban jails and UFW firewall rules](docs/screenshots/security.jpg)](docs/screenshots/security.jpg) |

### Application tools

Choose a site and open the tool you need. For WordPress, you can verify core files, inspect plugins and themes, and manage updates with WP-CLI.

[![WordPress controls and tabs for resources, Laravel, Git, staging, cPanel and Cloudflare](docs/screenshots/app-tools.jpg)](docs/screenshots/app-tools.jpg)

<details>
<summary>DNS management and backups</summary>

| DNS zones and records | Backup schedules and restores |
| :---: | :---: |
| [![BIND9 zone editor with A, CNAME and TXT records](docs/screenshots/dns.jpg)](docs/screenshots/dns.jpg) | [![On-demand backups, schedules and remote SSH storage](docs/screenshots/backups.jpg)](docs/screenshots/backups.jpg) |

</details>

## Supported services

| Area | What you can manage |
| --- | --- |
| Web and applications | Nginx with PHP-FPM, OpenLiteSpeed or licensed LiteSpeed Enterprise, per-site PHP versions, Node.js apps, Laravel and WordPress |
| Data and cache | MariaDB, PostgreSQL, phpMyAdmin, Redis and Memcached |
| Domains and email | BIND9 zones, Cloudflare address records, AutoSSL, mailboxes, forwarders and mail DNS records |
| Files and tasks | Browser file manager, Pure-FTPd accounts, cron jobs, backup schedules and remote SSH storage |
| Server operations | UFW rules, Fail2ban, software updates, resource graphs, service actions and audit logs |

Some tools require additional packages or credentials. See the [setup guide](docs/hosting-suite.tr.md) for prerequisites.

## Run a local demo

With Go 1.23 or later, Node.js 22 or later and npm installed, run these commands in a POSIX shell. The demo binds both interfaces to localhost and stores its data in a temporary directory.

```sh
git clone https://github.com/dangerover/velopanel.git
cd velopanel
(cd web && npm ci && npm run build)
export VELOPANEL_MODE=mock
export VELOPANEL_DATA_DIR="$(mktemp -d)"
export VELOPANEL_ADDR=127.0.0.1:8080
export VELOPANEL_HOSTING_ADDR=127.0.0.1:2082
echo "Sign-in details will be saved in $VELOPANEL_DATA_DIR/initial-credentials.txt"
go run .
```

Open [VeloPanel](http://127.0.0.1:8080), sign in with the generated credentials and create a demo site. Open [VeloHost](http://127.0.0.1:2082) to try its site tools. Mock mode simulates Linux services. A new demo starts without the sample sites shown above.

<details>
<summary>Run the demo with Docker instead</summary>

From the repository root, run the following commands. The image uses the demo credentials `admin` and `admin1234`. Keep both ports bound to localhost.

```sh
docker build -t velopanel-demo .
docker run --rm -p 127.0.0.1:8080:8080 -p 127.0.0.1:2082:2082 velopanel-demo
```

</details>

## Install on Ubuntu

Use a fresh **Ubuntu 24.04 LTS x86-64** server with root or sudo access. Start with 2 GB of RAM and 20 GB of disk space. Review the [installer](scripts/install-ubuntu.sh) before running it. It installs system packages, configures services and adds firewall rules.

```sh
sudo git clone https://github.com/dangerover/velopanel.git /opt/velopanel-src
cd /opt/velopanel-src
sudo bash scripts/install-ubuntu.sh
```

### First sign-in

1. Connect over a trusted HTTPS connection or an SSH tunnel. For example, run `ssh -N -L 18080:127.0.0.1:8080 user@server` on your computer and open `http://127.0.0.1:18080`.
2. Linux mode uses the system `root` account by default. To use a separate panel administrator, read the [sign-in guide](docs/hosting-suite.tr.md#sign-in-and-sessions) before enabling `VP_PANEL_ADMIN_ONLY=1`. The stored panel account has its own credentials in `/var/lib/velopanel/initial-credentials.txt` on first installation.
3. Open **Settings → Hostname & Panel SSL** to configure the panel certificate. Use **AutoSSL** for hosted sites. Set up two-factor authentication under **Settings → Password & Security**.
4. Create a site in **Sites & Domains** and grant access under **Panel Users**. Create FTP credentials separately under **FTP Accounts**.

### Default ports

| Interface | HTTP | HTTPS | Listener variables |
| --- | --- | --- | --- |
| VeloPanel administrator | 8080 | 8443 | `VELOPANEL_ADDR`, `VELOPANEL_TLS_ADDR` |
| VeloHost customer | 2082 | 2083 | `VELOPANEL_HOSTING_ADDR`, `VELOPANEL_HOSTING_TLS_ADDR` |
| Hosted websites | 80 | 443 | Managed by the selected web server |

Direct HTTPS listeners run in Linux mode. Restrict management ports to trusted networks and check the host and provider firewalls before connecting remotely.

<details>
<summary>Optional services and configuration</summary>

| Service | Default ports |
| --- | --- |
| phpMyAdmin | TCP 8081 |
| OpenLiteSpeed / LiteSpeed Enterprise WebAdmin | TCP 7081 / 7080 |
| BIND9 authoritative DNS | TCP and UDP 53 |
| Pure-FTPd / explicit FTPS | TCP 21 and passive range 30000–30500 |
| HTTP/3 on supported web servers | UDP 443 |

The installer creates the `velopanel` systemd service. Set environment overrides with `sudo systemctl edit velopanel` and restart the service after changes.

| Variable | Purpose |
| --- | --- |
| `VELOPANEL_MODE` | Select `linux` for server management or `mock` for a demo. |
| `VELOPANEL_DATA_DIR` | Store configuration and session data. The installer uses `/var/lib/velopanel`. |
| `VELOPANEL_WWW_ROOT` | Set the parent directory for hosted sites. The installer uses `/var/www`. |
| `VELOPANEL_ADMIN_USER`, `VELOPANEL_ADMIN_PASS` | Initialize the stored administrator on first startup. The default username is `admin` and the password is generated when omitted. |

</details>

## Upgrade an existing installation

Save the current binary and panel data before upgrading. Use a clean checkout of `main` owned by your build user. Build the web assets first so Go embeds the updated interface.

```sh
set -e
git pull --ff-only origin main
(cd web && npm ci && npm run build)
CGO_ENABLED=0 go build -trimpath -o velopanel .
sudo install -m 0755 velopanel /usr/local/bin/velopanel.new
sudo mv /usr/local/bin/velopanel.new /usr/local/bin/velopanel
sudo systemctl restart velopanel
sudo systemctl status velopanel --no-pager
curl -fsS http://127.0.0.1:8080/api/health
```

Adjust the health check if you changed the administrator port. Inspect startup logs with `sudo journalctl -u velopanel -n 50 --no-pager`. The [setup guide](docs/hosting-suite.tr.md) covers optional dependencies, migration steps and pre-release checks.

## License

[MIT](LICENSE)
