package driver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

func (d *LinuxDriver) GetUpdatesStatus() (*UpdatesReport, error) {
	d.mu.RLock()
	cached := d.updCache
	running := d.updRunning
	target := d.updTarget
	logStr := d.updLog.String()
	d.mu.RUnlock()

	if cached == nil {
		// Quick initial snapshot without running apt-get update
		rep := d.buildUpdatesSnapshot(false)
		d.mu.Lock()
		d.updCache = rep
		d.mu.Unlock()
		cached = rep
	}

	cp := *cached
	cp.Updating = running
	cp.UpdatingTarget = target
	cp.UpdateLog = logStr
	return &cp, nil
}

func (d *LinuxDriver) CheckUpdates() (*UpdatesReport, error) {
	rep := d.buildUpdatesSnapshot(true)
	d.mu.Lock()
	d.updCache = rep
	running := d.updRunning
	target := d.updTarget
	logStr := d.updLog.String()
	d.mu.Unlock()

	cp := *rep
	cp.Updating = running
	cp.UpdatingTarget = target
	cp.UpdateLog = logStr
	return &cp, nil
}

func (d *LinuxDriver) buildUpdatesSnapshot(refreshApt bool) *UpdatesReport {
	if refreshApt {
		_, _ = runCmd(90*time.Second, "apt-get", "update", "-qq")
	}

	// Parse apt upgradable packages once
	upgradableOut, _ := runCmd(20*time.Second, "apt", "list", "--upgradable")
	var phpPkgs, mariaPkgs, nginxPkgs []string
	var mariaLatest, nginxLatest string

	for _, line := range strings.Split(upgradableOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Listing") || !strings.Contains(line, "/") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pkg := strings.SplitN(fields[0], "/", 2)[0]
		newVer := fields[1]
		entry := fmt.Sprintf("%s → %s", pkg, newVer)

		switch {
		case strings.HasPrefix(pkg, "php") || strings.HasPrefix(pkg, "lsphp"):
			phpPkgs = append(phpPkgs, entry)
		case strings.HasPrefix(pkg, "mariadb") || strings.HasPrefix(pkg, "libmariadb"):
			mariaPkgs = append(mariaPkgs, entry)
			if pkg == "mariadb-server" || mariaLatest == "" {
				mariaLatest = cleanAptVer(newVer)
			}
		case strings.HasPrefix(pkg, "nginx"):
			nginxPkgs = append(nginxPkgs, entry)
			if pkg == "nginx" || nginxLatest == "" {
				nginxLatest = cleanAptVer(newVer)
			}
		}
	}

	// 1. Multi-PHP & LSPHP
	var installedPHPs []string
	for _, v := range supportedPHPVersions {
		if _, err := os.Stat(fmt.Sprintf("/usr/bin/php%s", v)); err == nil {
			if out, err := runCmd(3*time.Second, fmt.Sprintf("php%s", v), "-r", "echo PHP_VERSION;"); err == nil {
				installedPHPs = append(installedPHPs, strings.TrimSpace(out))
			}
		}
	}
	phpCurrent := strings.Join(installedPHPs, ", ")
	if phpCurrent == "" {
		phpCurrent = "Kurulu degil"
	}
	phpLatest := "Guncel"
	if len(phpPkgs) > 0 {
		phpLatest = fmt.Sprintf("%d paket guncellemesi", len(phpPkgs))
	}
	phpComp := ComponentUpdate{
		ID:              "php",
		Name:            "Multi-PHP & LSPHP",
		Installed:       len(installedPHPs) > 0,
		CurrentVersion:  phpCurrent,
		LatestVersion:   phpLatest,
		UpdateAvailable: len(phpPkgs) > 0,
		Packages:        phpPkgs,
		Detail:          "Ondrej PHP-FPM (7.4–8.4) ve LiteSpeed LSPHP paketleri",
	}

	// 2. MariaDB
	mariaCur := ""
	if out, err := runCmd(4*time.Second, "dpkg-query", "-W", "-f=${Version}", "mariadb-server"); err == nil {
		mariaCur = cleanAptVer(strings.TrimSpace(out))
	}
	if mariaLatest == "" {
		mariaLatest = mariaCur
	}
	mariaComp := ComponentUpdate{
		ID:              "mariadb",
		Name:            "MariaDB Veritabani",
		Installed:       mariaCur != "",
		CurrentVersion:  mariaCur,
		LatestVersion:   mariaLatest,
		UpdateAvailable: len(mariaPkgs) > 0,
		Packages:        mariaPkgs,
		Detail:          "MariaDB Server & Client paketleri",
	}

	// 3. phpMyAdmin
	pmaCur := detectPhpMyAdminVersion()
	pmaLatest := fetchLatestPhpMyAdminVersion()
	if pmaLatest == "" {
		pmaLatest = pmaCur
	}
	pmaAvail := pmaCur != "" && pmaLatest != "" && pmaCur != pmaLatest
	pmaComp := ComponentUpdate{
		ID:              "phpmyadmin",
		Name:            "phpMyAdmin",
		Installed:       pmaCur != "",
		CurrentVersion:  pmaCur,
		LatestVersion:   pmaLatest,
		UpdateAvailable: pmaAvail,
		Detail:          "Web veritabani yoneticisi (/usr/share/velopanel-pma)",
	}

	// 4. LiteSpeed Enterprise
	lsInstalled := d.isLiteSpeedInstalled()
	lsCur := ""
	if lsInstalled {
		if b, err := os.ReadFile("/usr/local/lsws/VERSION"); err == nil {
			lsCur = strings.TrimSpace(string(b))
		}
	}
	lsLatest := fetchLatestLiteSpeedVersion()
	if lsLatest == "" {
		lsLatest = lsCur
	}
	lsAvail := lsInstalled && lsCur != "" && lsLatest != "" && lsCur != lsLatest
	lsComp := ComponentUpdate{
		ID:              "litespeed",
		Name:            "LiteSpeed Enterprise (LSWS)",
		Installed:       lsInstalled,
		CurrentVersion:  lsCur,
		LatestVersion:   lsLatest,
		UpdateAvailable: lsAvail,
		Detail:          "Resmi LiteSpeed Enterprise (lsup.sh ile kesintisiz guncelleme)",
	}

	// 5. Nginx
	nginxCur := ""
	if out, err := runCmd(4*time.Second, "dpkg-query", "-W", "-f=${Version}", "nginx"); err == nil {
		nginxCur = cleanAptVer(strings.TrimSpace(out))
	}
	if nginxLatest == "" {
		nginxLatest = nginxCur
	}
	nginxComp := ComponentUpdate{
		ID:              "nginx",
		Name:            "Nginx Web Sunucusu",
		Installed:       nginxCur != "",
		CurrentVersion:  nginxCur,
		LatestVersion:   nginxLatest,
		UpdateAvailable: len(nginxPkgs) > 0,
		Packages:        nginxPkgs,
		Detail:          "Nginx HTTP/HTTPS sunucu paketleri",
	}

	comps := []ComponentUpdate{phpComp, mariaComp, pmaComp, lsComp, nginxComp}
	total := 0
	for _, c := range comps {
		if c.UpdateAvailable {
			total++
		}
	}

	return &UpdatesReport{
		CheckedAt:      time.Now().Format("2006-01-02 15:04:05"),
		TotalAvailable: total,
		Components:     comps,
	}
}

func cleanAptVer(v string) string {
	// e.g. "1:10.11.14-0ubuntu0.24.04.1" -> "10.11.14"
	if idx := strings.Index(v, ":"); idx != -1 {
		v = v[idx+1:]
	}
	if idx := strings.Index(v, "-"); idx != -1 {
		v = v[:idx]
	}
	return strings.TrimSpace(v)
}

func detectPhpMyAdminVersion() string {
	if b, err := os.ReadFile("/usr/share/velopanel-pma/package.json"); err == nil {
		var pkg struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(b, &pkg) == nil && pkg.Version != "" {
			return strings.TrimSpace(pkg.Version)
		}
	}
	if b, err := os.ReadFile("/usr/share/velopanel-pma/libraries/classes/Version.php"); err == nil {
		re := regexp.MustCompile(`VERSION\s*=\s*'([0-9\.]+)'`)
		if m := re.FindStringSubmatch(string(b)); len(m) > 1 {
			return m[1]
		}
	}
	return ""
}

func fetchLatestPhpMyAdminVersion() string {
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get("https://www.phpmyadmin.net/home_page/version.json")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if err != nil {
		return ""
	}
	var meta struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &meta); err == nil {
		return strings.TrimSpace(meta.Version)
	}
	return ""
}

func fetchLatestLiteSpeedVersion() string {
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get("http://update.litespeedtech.com/ws/latest.php")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return ""
	}
	first := strings.Split(strings.TrimSpace(string(body)), "\n")[0]
	re := regexp.MustCompile(`([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
	if m := re.FindStringSubmatch(first); len(m) > 1 {
		return m[1]
	}
	return ""
}

func (d *LinuxDriver) appendUpdLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.updLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.updLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) ApplyUpdate(target string) error {
	switch target {
	case "php", "mariadb", "phpmyadmin", "litespeed", "nginx", "all":
	default:
		return fmt.Errorf("gecersiz guncelleme hedefi: %s", target)
	}

	d.mu.Lock()
	if d.updRunning {
		d.mu.Unlock()
		return errors.New("baska bir guncelleme islemi zaten devam ediyor")
	}
	d.updRunning = true
	d.updTarget = target
	d.updLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			rep := d.buildUpdatesSnapshot(false)
			d.mu.Lock()
			d.updCache = rep
			d.updRunning = false
			d.updTarget = ""
			d.mu.Unlock()
		}()

		runTarget := func(t string) {
			switch t {
			case "php":
				d.appendUpdLog("=== [PHP & LSPHP] Paket guncellemeleri uygulanıyor ===")
				script := `export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
PKGS=$(apt list --upgradable 2>/dev/null | awk -F/ '/^(php|lsphp)/ {print $1}')
if [ -z "$PKGS" ]; then
  echo "Tum PHP ve LSPHP paketleri zaten guncel."
else
  echo "Guncellenen paketler: $PKGS"
  apt-get install -y -o Dpkg::Options::="--force-confold" --only-upgrade $PKGS
  for v in 7.4 8.1 8.2 8.3 8.4; do
    systemctl is-active --quiet php${v}-fpm && systemctl restart php${v}-fpm || true
  done
  if [ -x /usr/local/lsws/bin/lswsctrl ]; then
    /usr/local/lsws/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/lsws/bin/lswsctrl reload || true
  fi
fi`
				out, err := runBashWithLog(10*time.Minute, script)
				d.appendUpdLog(tailString(out, 3000))
				if err != nil {
					d.appendUpdLog("HATA (PHP): " + err.Error())
				}

			case "mariadb":
				d.appendUpdLog("=== [MariaDB] Paket guncellemeleri uygulanıyor ===")
				script := `export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
PKGS=$(apt list --upgradable 2>/dev/null | awk -F/ '/^(mariadb|libmariadb)/ {print $1}')
if [ -z "$PKGS" ]; then
  echo "MariaDB zaten guncel."
else
  echo "Guncellenen paketler: $PKGS"
  apt-get install -y -o Dpkg::Options::="--force-confold" --only-upgrade $PKGS
  systemctl is-active --quiet mariadb && systemctl restart mariadb || true
fi`
				out, err := runBashWithLog(10*time.Minute, script)
				d.appendUpdLog(tailString(out, 3000))
				if err != nil {
					d.appendUpdLog("HATA (MariaDB): " + err.Error())
				}

			case "nginx":
				d.appendUpdLog("=== [Nginx] Paket guncellemeleri uygulanıyor ===")
				script := `export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
PKGS=$(apt list --upgradable 2>/dev/null | awk -F/ '/^nginx/ {print $1}')
if [ -z "$PKGS" ]; then
  echo "Nginx zaten guncel."
else
  apt-get install -y -o Dpkg::Options::="--force-confold" --only-upgrade $PKGS
  systemctl is-active --quiet nginx && nginx -t && systemctl reload nginx || true
fi`
				out, err := runBashWithLog(5*time.Minute, script)
				d.appendUpdLog(tailString(out, 2500))
				if err != nil {
					d.appendUpdLog("HATA (Nginx): " + err.Error())
				}

			case "phpmyadmin":
				d.appendUpdLog("=== [phpMyAdmin] Son stabil surum indiriliyor ve guncelleniyor ===")
				script := `set -euo pipefail
PMA_DIR="/usr/share/velopanel-pma"
PMA_NEW="/usr/share/velopanel-pma.new"
PMA_BAK="/usr/share/velopanel-pma.bak"
rm -rf "$PMA_NEW" "$PMA_BAK" /tmp/pma-upd.tar.gz
mkdir -p "$PMA_NEW"
curl -fsSL "https://www.phpmyadmin.net/downloads/phpMyAdmin-latest-all-languages.tar.gz" -o /tmp/pma-upd.tar.gz
tar -xzf /tmp/pma-upd.tar.gz --strip-components=1 -C "$PMA_NEW"
rm -f /tmp/pma-upd.tar.gz
if [ -f "$PMA_DIR/config.inc.php" ]; then
  cp -a "$PMA_DIR/config.inc.php" "$PMA_NEW/config.inc.php"
fi
chown -R www-data:www-data "$PMA_NEW"
if [ -d "$PMA_DIR" ]; then
  mv "$PMA_DIR" "$PMA_BAK"
fi
mv "$PMA_NEW" "$PMA_DIR"
rm -rf "$PMA_BAK"
echo "phpMyAdmin basariyla guncellendi!"`
				out, err := runBashWithLog(5*time.Minute, script)
				d.appendUpdLog(tailString(out, 2500))
				if err != nil {
					d.appendUpdLog("HATA (phpMyAdmin): " + err.Error())
				}

			case "litespeed":
				if !d.isLiteSpeedInstalled() {
					d.appendUpdLog("LiteSpeed Enterprise kurulu degil, atlandi.")
					return
				}
				d.appendUpdLog("=== [LiteSpeed Enterprise] Resmi lsup.sh ile guncelleniyor ===")
				latest := fetchLatestLiteSpeedVersion()
				safeVer := regexp.MustCompile(`[^0-9\.]`).ReplaceAllString(latest, "")
				flag := "-f"
				if safeVer != "" {
					flag = "-f -v " + safeVer
				}
				script := fmt.Sprintf(`/usr/local/lsws/admin/misc/lsup.sh %s
touch /usr/local/lsws/admin/conf/enable_webadmin
chown lsadm:lsadm /usr/local/lsws/admin/conf/enable_webadmin || true
/usr/local/lsws/bin/lshttpd -v`, flag)
				out, err := runBashWithLog(8*time.Minute, script)
				d.appendUpdLog(tailString(out, 3000))
				if err != nil {
					d.appendUpdLog("HATA (LiteSpeed): " + err.Error())
				} else if d.isLiteSpeedActive() {
					_ = d.ControlLiteSpeed("restart")
				}
			}
		}

		if target == "all" {
			for _, t := range []string{"php", "mariadb", "phpmyadmin", "litespeed", "nginx"} {
				runTarget(t)
			}
		} else {
			runTarget(target)
		}
		d.appendUpdLog("=== Guncelleme islemi tamamlandi! ===")
	}()

	return nil
}
