# VeloPanel 1.1.0-beta.1

Test this release on a separate Linux host before deploying it to production. Existing sites keep their current settings and runtime users. Configure credentials for external services on the server and keep secrets out of Git.

## Build and test locally

Use Go 1.23 or later, Node.js 22 or later, and npm. Build the frontend first because the Go binary embeds the compiled web assets. The last command uses the PHP CLI to check the WHMCS module’s syntax.

```sh
cd web
npm ci
npm run build
cd ..
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o velopanel .
php -l integrations/whmcs/velopanel/velopanel.php
```

For local testing, run the panel in mock mode. Set the mode explicitly when running as root on Linux. Find the initial sign-in credentials in `initial-credentials.txt` in the test data directory.

```sh
export VELOPANEL_MODE=mock
export VELOPANEL_ADDR=127.0.0.1:8080
export VELOPANEL_HOSTING_ADDR=127.0.0.1:2082
go run .
```

## Customers and resellers

1. **Create a plan** in **Plans & Resellers**. A limit of zero means unlimited. Enter CPU capacity as a percentage. For example, 100% represents one logical CPU.
2. **Assign the plan to a site.** Limits apply separately to each site. MariaDB and PostgreSQL databases count toward the same quota. The domain quota includes the primary domain and additional domains. It excludes the primary domain’s `www` alias.
3. **Grant access** by selecting a panel user as an additional owner or reseller. VeloHost users can switch between assigned sites with their existing permissions. Resellers can create customer accounts on assigned sites, up to a total of 50 accounts per site. They can enable or disable only the accounts they create. Customer accounts inherit neither virtual host configuration rights nor reseller privileges. When you remove a reseller’s assignment, their customer accounts also lose panel access to that site. Only administrators can create sites.
4. **Automatic FTP synchronization.** Creating a panel account with FTP permission automatically provisions a matching Pure-FTPd account. Changing the panel password keeps Pure-FTPd synchronized, and suspending or deleting the panel user revokes FTP access automatically.
5. **Review site usage.** The panel measures file sizes and counts entries in the site directory. Monthly traffic is the sum of response body sizes in the available Nginx, OpenLiteSpeed, or LiteSpeed Enterprise access logs for the current month. It excludes deleted logs, FTP transfers, and email traffic. By default, reaching the traffic limit triggers an alert. For Nginx sites with a dedicated user, you can also configure the plan to return HTTP 429 when the site reaches its limit. VeloPanel checks the available logs about every five minutes. It lifts the restriction if measurements are incomplete or usage drops below the limit, including at the start of a new month. Retain a full month of logs for accurate accounting.

## Nginx and Linux resource limits

Select **Dedicated Linux user and application pool (Nginx)** when creating a site. The Linux driver creates a dedicated account and, when needed, a PHP-FPM service and Unix socket. PHP-FPM starts workers on demand.

Install the selected PHP version on the server first. VeloPanel recommends PHP 8.5 for new sites. Check the [PHP support schedule](https://www.php.net/supported-versions.php) and test your application for compatibility.

- **Runtime users.** Site-specific cron jobs, FTP accounts, and Node.js applications run under the site’s Linux account. You cannot switch to LiteSpeed while any site uses a dedicated account. Keep legacy sites that share a runtime user separate from untrusted customers.
- **CPU and memory.** Go to **App Tools → Resources** and select **Apply plan limits**. VeloPanel uses systemd to limit the PHP-FPM or Node.js service. Static sites have no application service. Reapply limits whenever you change the plan.
- **Disk space and inodes.** Use a filesystem that supports user quotas, install `setquota`, and set `VP_QUOTA_MOUNT` to the filesystem’s mount point. If the filesystem quota fails, CPU and memory limits may already be in effect.
- **Site removal.** Deleting a site leaves its dedicated Linux account in place. Review any remaining accounts and Supervisor jobs and remove them when no longer needed.
- **Restoring sites.** Backup and restore behavior is unchanged in this release. A restore may set file ownership to `www-data`. For a site with a dedicated account, run **Repair file ownership** and verify the owner before reopening traffic. Older archives may lack the new configuration files.

## Sign-in and sessions

Administrators can enable two-factor authentication under **Settings → Password & Security**. Customers can open **Password & Security** from their hosting panel. Enter the setup key in your authenticator app, then confirm the six-digit code. Store the eight single-use recovery codes securely.

VeloPanel keeps the session list in memory. Restarting the panel signs everyone out of their browser sessions.

- `VP_REQUIRE_ADMIN_MFA=1` requires administrators to set up two-factor authentication at first sign-in. Complete setup over HTTPS from a trusted network.
- `VP_PANEL_ADMIN_ONLY=1` disables web sign-in with the Linux system password and uses the panel’s stored administrator account. Before enabling it, verify the administrator credentials and confirm that you have console access. The stored administrator name may differ on older installations.
- VeloPanel stores MFA settings and recovery code hashes in the panel data directory. Only the service account can read these files. Restrict access to the directory.

### Service controls and settings

On **Overview**, select the gear beside a service to open its management page. PHP-FPM opens the matching PHP version, and PostgreSQL opens its own database tab. **Active SSL Certificates** opens AutoSSL for site certificates. To manage the panel certificate, open **Settings → Hostname & Panel SSL**.

**Services → Web Server** shows the selected engine and its running state separately. Switch engines here before starting a different web server. The dashboard disables restarts for other web engines.

In **Settings → Password & Security**, the password form matches the administrator sign-in method. When `VP_PANEL_ADMIN_ONLY=1` is enabled, the Linux root password is managed separately in **Settings → System & Power**. This section also contains reboot and shutdown controls.

### Audit log

**Security Center** shows the 100 most recent changes for the current month. Each entry in `audit-YYYY-MM.jsonl` includes a request ID, the panel username, timestamp, request type, and status code. The log excludes request bodies, form values, and passwords. Set a retention policy for older logs on the server.

## Notifications and integrations

Set these variables in the service environment or in a systemd `EnvironmentFile` with restricted permissions. Restart the service to load the changes. Mock mode disables Linux operations and notifications.

| Variable | Purpose |
| --- | --- |
| `VP_WEBHOOK` | Sends JSON with a `text` field to an HTTPS endpoint. |
| `VP_TELEGRAM_TOKEN` and `VP_TELEGRAM_CHAT` | Send notifications through the [Telegram Bot API](https://core.telegram.org/bots/api#sendmessage). |
| `VP_MAIL_TO` | Sets the recipient for email alerts sent through the local `sendmail` service. |
| `VP_MONITOR_HTTP=1` | Sends an HTTP `HEAD` request to the local web server using the site’s domain. This check covers the local server only. |
| `VP_CF_TOKEN` and `VP_CF_ZONE` | Create A or AAAA records in one [Cloudflare DNS zone](https://developers.cloudflare.com/api/resources/dns/subresources/records/methods/create/). Grant DNS editing permissions only for that zone. |
| `VP_METRICS_TOKEN` | Grants read-only access to metrics on a remote server. |
| `VP_FLEET_TOKEN` | Optionally authorizes remote Nginx configuration checks and reloads. |
| `VP_BILLING_TOKEN` | Authenticates WHMCS account operations. |

VeloPanel checks disk usage, MariaDB, the selected web server, quotas, PHP versions, and certificates about every five minutes. It sends notifications when a status changes. Use a different random value of at least 32 characters for each panel API token. Remote endpoints must present a valid HTTPS certificate.

### Monitor multiple servers

Open **Overview → Server Fleet** to view remote servers. Create `fleet.json` in the administrator panel’s data directory and set its permissions to `0600`. Use a JSON array with one object per remote server.

| Field | Value |
| --- | --- |
| `Name` | Display name for the server |
| `URL` | HTTPS base URL of the remote panel |
| `Token` | Metrics token for that server |

The **Servers** view shows CPU usage, disk usage, and site count. Select a server’s name to open its panel.

To manage Nginx remotely, set `VP_FLEET_TOKEN` only on the remote servers you want to manage. Enter the same value in the corresponding `ControlToken` field in the central panel’s `fleet.json`. Use a separate token from those used for metrics and billing. The remote server validates the Nginx configuration before reloading it.

### Connect WHMCS

Copy the [VeloPanel module directory](../integrations/whmcs/velopanel) to `modules/servers/velopanel` in your WHMCS installation.

1. Set the server hostname to the hostname covered by the panel’s HTTPS certificate.
2. Enter the billing token as the server password.
3. In **Plan**, enter the exact name of an existing VeloPanel plan.

The module connects over HTTPS on port 8443. It implements the [WHMCS provisioning functions](https://developers.whmcs.com/provisioning-modules/supported-functions/) for account creation, plan changes, suspension, and reactivation. Suspension affects website and panel access. Manage FTP, cron, and email separately. Account deletion is manual.

## Application tools

### WordPress

Install [WP-CLI](https://developer.wordpress.org/cli/commands/plugin/update/) to verify core files, toggle maintenance mode, list themes and plugins, install updates, and configure automatic updates. To install a specific WordPress core version, enter it in the version field. Changing the core version leaves the database, themes, and plugins at their current versions.

### Laravel

Queue workers require the PHP CLI, Supervisor, and the `/etc/supervisor/conf.d` directory. The panel offers a fixed set of Artisan commands.

### ClamAV

Install `clamscan` and keep its signature database up to date. Scans leave files in place.

### Git deployment

Install Git and rsync, then select a public GitHub or GitLab repository using its HTTPS URL and choose a branch. The first deployment runs immediately. Automatic deployment checks the branch for subsequent changes. VeloPanel updates files in place and retains old files. Run builds and install dependencies separately.

### Staging

Create an empty destination site with a dedicated Linux user. Check the source files for sensitive data before copying the public web files. Use separate application secrets and a dedicated database for the staging environment.

To copy a MariaDB database, enter the name of a database assigned to the source site and select **Clone database**. VeloPanel creates a new database and user on the destination site. Update the database connection settings and URLs in the staging configuration.

### cPanel migration

1. As a server administrator, place a trusted archive at `/var/lib/velopanel-import/USER.tar.gz`. Replace `USER` with the cPanel username. Only root should have write access to the import directory.
2. Select **Prepare archive** to extract regular web files from `homedir/public_html` and SQL files matching `mysql/NAME.sql`. The limits are 8 GiB of uncompressed data, 1 GiB per file, and 200,000 entries. If you already extracted the account to `/var/lib/velopanel-import/USER`, skip this step.
3. Preview the file count and total size, then copy the web files to an empty destination site.
4. For each database, enter the SQL filename without the `.sql` extension and select **Import MariaDB data**. Each import uses a new database. Save the connection details displayed when the import finishes.
5. Migrate email, DNS records, application settings, and secrets manually. Handle any unsupported SQL statements separately. Test the destination before changing DNS.

## Pre-release checks

The Go tests use a mock driver to check site switching, user permissions, quotas, MFA, session revocation, WHMCS operations, traffic accounting, and pool configuration.

On a separate Linux host, verify that services start and check file permissions, network connectivity, certificates, and isolation between customers. Use test accounts when first trying external write operations with real API credentials.
