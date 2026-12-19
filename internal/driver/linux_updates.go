package driver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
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
	// Always check fresh reboot-required flag
	cp.RebootRequired, cp.RebootPackages = detectRebootRequired()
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

func isKernelPackage(pkg string) bool {
	prefixes := []string{
		"linux-image",
		"linux-headers",
		"linux-modules",
		"linux-generic",
		"linux-virtual",
		"linux-hwe",
		"linux-cloud-tools",
		"linux-tools",
		"linux-base",
		"linux-firmware",
		"linux-libc-dev",
		"initramfs-tools",
	}
	for _, p := range prefixes {
		if pkg == p || strings.HasPrefix(pkg, p+"-") || strings.HasPrefix(pkg, p+".") {
			return true
		}
	}
	return false
}

func detectOSPrettyName() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"' \r\n")
		}
	}
	return "Linux"
}

func detectRunningKernel() string {
	out, err := runCmd(3*time.Second, "uname", "-r")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func detectRebootRequired() (bool, []string) {
	if _, err := os.Stat("/var/run/reboot-required"); err != nil {
		return false, nil
	}
	var pkgs []string
	if b, err := os.ReadFile("/var/run/reboot-required.pkgs"); err == nil {
		seen := map[string]bool{}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !seen[line] {
				seen[line] = true
				pkgs = append(pkgs, line)
			}
		}
	}
	return true, pkgs
}

func (d *LinuxDriver) buildUpdatesSnapshot(refreshApt bool) *UpdatesReport {
	if refreshApt {
		_, _ = runCmd(90*time.Second, "apt-get", "update", "-qq")
	}

	osPretty := detectOSPrettyName()
	runningKernel := detectRunningKernel()
	rebootReq, rebootPkgs := detectRebootRequired()

	// Parse apt upgradable packages once
	upgradableOut, _ := runCmd(25*time.Second, "apt", "list", "--upgradable")
	var linuxPkgs, kernelPkgs, phpPkgs, mariaPkgs, nginxPkgs []string
	var kernelLatest, mariaLatest, nginxLatest string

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
		case isKernelPackage(pkg):
			kernelPkgs = append(kernelPkgs, entry)
			if strings.HasPrefix(pkg, "linux-image-") || strings.HasPrefix(pkg, "linux-generic") || strings.HasPrefix(pkg, "linux-virtual") {
				kernelLatest = cleanAptVer(newVer)
			} else if kernelLatest == "" {
				kernelLatest = fmt.Sprintf("%d kernel pkg(s)", len(kernelPkgs))
			}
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
		default:
			linuxPkgs = append(linuxPkgs, entry)
		}
	}

	// 0a. Linux OS & System Packages
	linuxLatest := "Up to date"
	if len(linuxPkgs) > 0 {
		linuxLatest = fmt.Sprintf("%d package update(s)", len(linuxPkgs))
	}
	linuxComp := ComponentUpdate{
		ID:              "linux",
		Name:            "Linux OS & System Packages",
		Installed:       true,
		CurrentVersion:  osPretty,
		LatestVersion:   linuxLatest,
		UpdateAvailable: len(linuxPkgs) > 0,
		Packages:        linuxPkgs,
		Detail:          "APT security patches, libraries, OpenSSL, systemd & core OS packages",
	}

	// 0b. Linux Kernel
	if kernelLatest == "" {
		if len(kernelPkgs) > 0 {
			kernelLatest = fmt.Sprintf("%d kernel package(s)", len(kernelPkgs))
		} else {
			kernelLatest = runningKernel
		}
	}
	kernelDetail := "Linux kernel image, modules, headers & initramfs (reboot activates new kernel)"
	if rebootReq {
		kernelDetail = "Reboot required to activate newly installed kernel / system libraries"
	}
	kernelComp := ComponentUpdate{
		ID:              "kernel",
		Name:            "Linux Kernel",
		Installed:       runningKernel != "",
		CurrentVersion:  runningKernel,
		LatestVersion:   kernelLatest,
		UpdateAvailable: len(kernelPkgs) > 0,
		Packages:        kernelPkgs,
		Detail:          kernelDetail,
	}

	// 1. Multi-PHP & LSPHP
	var installedPHPs []string
	for _, v := range supportedPHPVersions {
		var fpmVer, lsVer string
		if _, err := os.Stat(fmt.Sprintf("/usr/bin/php%s", v)); err == nil {
			if out, err := runCmd(3*time.Second, fmt.Sprintf("php%s", v), "-r", "echo PHP_VERSION;"); err == nil {
				fpmVer = strings.TrimSpace(out)
			}
		}
		shortVer := strings.ReplaceAll(v, ".", "")
		lsVer = detectLSPHPFullVersion(shortVer)
		if lsVer != "" && lsVer != fpmVer {
			if fpmVer != "" {
				installedPHPs = append(installedPHPs, fmt.Sprintf("%s (LSPHP %s)", fpmVer, lsVer))
			} else {
				installedPHPs = append(installedPHPs, fmt.Sprintf("%s (LSPHP)", lsVer))
			}
		} else if fpmVer != "" {
			installedPHPs = append(installedPHPs, fpmVer)
		}
	}
	phpCurrent := strings.Join(installedPHPs, ", ")
	if phpCurrent == "" {
		phpCurrent = "Not installed"
	}
	phpLatest := "Up to date"
	if len(phpPkgs) > 0 {
		phpLatest = fmt.Sprintf("%d package update(s)", len(phpPkgs))
	}
	phpComp := ComponentUpdate{
		ID:              "php",
		Name:            "Multi-PHP & LSPHP",
		Installed:       len(installedPHPs) > 0,
		CurrentVersion:  phpCurrent,
		LatestVersion:   phpLatest,
		UpdateAvailable: len(phpPkgs) > 0,
		Packages:        phpPkgs,
		Detail:          "Ondrej/Sury PHP-FPM (7.4–8.6) & LiteSpeed LSPHP packages",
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
		Name:            "MariaDB Database",
		Installed:       mariaCur != "",
		CurrentVersion:  mariaCur,
		LatestVersion:   mariaLatest,
		UpdateAvailable: len(mariaPkgs) > 0,
		Packages:        mariaPkgs,
		Detail:          "MariaDB Server & Client packages",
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
		Detail:          "Web database manager (/usr/share/velopanel-pma)",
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
		Detail:          "Official LiteSpeed Enterprise (zero-downtime lsup.sh upgrades)",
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
		Name:            "Nginx Web Server",
		Installed:       nginxCur != "",
		CurrentVersion:  nginxCur,
		LatestVersion:   nginxLatest,
		UpdateAvailable: len(nginxPkgs) > 0,
		Packages:        nginxPkgs,
		Detail:          "Nginx HTTP/HTTPS server packages",
	}

	comps := []ComponentUpdate{linuxComp, kernelComp, phpComp, mariaComp, pmaComp, lsComp, nginxComp}
	total := 0
	for _, c := range comps {
		if c.UpdateAvailable {
			total++
		}
	}

	return &UpdatesReport{
		CheckedAt:      time.Now().Format("2006-01-02 15:04:05"),
		OSPrettyName:   osPretty,
		RunningKernel:  runningKernel,
		RebootRequired: rebootReq,
		RebootPackages: rebootPkgs,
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
	case "linux", "kernel", "php", "mariadb", "phpmyadmin", "litespeed", "nginx", "all":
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
			case "linux":
				d.appendUpdLog("=== [Linux OS] Sistem ve guvenlik paket guncellemeleri uygulanıyor ===")
				script := `export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
PKGS=$(apt list --upgradable 2>/dev/null | awk -F/ 'NR>1 && $1 !~ /^(linux-image|linux-headers|linux-modules|linux-generic|linux-virtual|linux-hwe|linux-cloud-tools|linux-tools|linux-base|linux-firmware|linux-libc-dev|initramfs-tools|php|lsphp|mariadb|libmariadb|nginx)/ {print $1}')
if [ -z "$PKGS" ]; then
  echo "Tum Linux sistem paketleri zaten guncel."
else
  echo "Guncellenen Linux paketleri:"
  echo "$PKGS"
  apt-get install -y -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold" --only-upgrade $PKGS
fi
if [ -f /var/run/reboot-required ]; then
  echo "UYARI: Yeni sistem kutuphaneleri icin sunucunun yeniden baslatilmasi onerilir (/var/run/reboot-required)."
fi`
				out, err := runBashWithLog(15*time.Minute, script)
				d.appendUpdLog(tailString(out, 3500))
				if err != nil {
					d.appendUpdLog("HATA (Linux OS): " + err.Error())
				}

			case "kernel":
				d.appendUpdLog("=== [Linux Kernel] Cekirdek (Kernel) guncellemeleri uygulanıyor ===")
				script := `export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
PKGS=$(apt list --upgradable 2>/dev/null | awk -F/ 'NR>1 && $1 ~ /^(linux-image|linux-headers|linux-modules|linux-generic|linux-virtual|linux-hwe|linux-cloud-tools|linux-tools|linux-base|linux-firmware|linux-libc-dev|initramfs-tools)/ {print $1}')
if [ -z "$PKGS" ]; then
  echo "Linux cekirdegi (Kernel) zaten en guncel surumde."
else
  echo "Guncellenen Kernel paketleri:"
  echo "$PKGS"
  apt-get install -y --with-new-pkgs -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold" $PKGS
  if command -v update-grub >/dev/null 2>&1; then
    update-grub || true
  fi
fi
echo "Aktif Kernel: $(uname -r)"
if [ -f /var/run/reboot-required ]; then
  echo "UYARI: Yeni Kernel surumunun devreye girmesi icin sunucuyu yeniden baslatmaniz gerekiyor."
fi`
				out, err := runBashWithLog(15*time.Minute, script)
				d.appendUpdLog(tailString(out, 3500))
				if err != nil {
					d.appendUpdLog("HATA (Linux Kernel): " + err.Error())
				}

			case "php":
				d.appendUpdLog("=== [PHP & LSPHP] Paket guncellemeleri uygulanıyor ===")
				script := `export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
PKGS=$(apt list --upgradable 2>/dev/null | awk -F/ '/^(php|lsphp)/ {print $1}')
if [ -z "$PKGS" ]; then
  echo "Tum PHP ve LSPHP paketleri zaten guncel."
else
  echo "Guncellenen paketler: $PKGS"
  apt-get install -y -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold" --only-upgrade $PKGS
  for v in 7.4 8.1 8.2 8.3 8.4 8.5 8.6; do
    systemctl is-active --quiet php${v}-fpm && systemctl restart php${v}-fpm || true
  done
  if [ -x /usr/local/lsws/bin/lswsctrl ]; then
    /usr/local/lsws/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/lsws/bin/lswsctrl reload || true
  fi
  if [ -x /usr/local/ols/bin/lswsctrl ]; then
    /usr/local/ols/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/ols/bin/lswsctrl reload || true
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
  apt-get install -y -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold" --only-upgrade $PKGS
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
  apt-get install -y -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold" --only-upgrade $PKGS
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
			// Single coherent apt dist-upgrade covers Linux OS + Kernel + PHP + MariaDB + Nginx without partial dependency conflicts
			d.appendUpdLog("=== [APT Full Upgrade] Linux OS, Kernel, PHP, MariaDB ve Nginx guncellemeleri uygulanıyor ===")
			fullAptScript := `export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get dist-upgrade -y -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold"
if command -v update-grub >/dev/null 2>&1; then
  update-grub || true
fi
for v in 7.4 8.1 8.2 8.3 8.4 8.5 8.6; do
  systemctl is-active --quiet php${v}-fpm && systemctl restart php${v}-fpm || true
done
systemctl is-active --quiet mariadb && systemctl reload-or-restart mariadb || true
systemctl is-active --quiet nginx && nginx -t && systemctl reload nginx || true
if [ -x /usr/local/lsws/bin/lswsctrl ]; then
  /usr/local/lsws/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/lsws/bin/lswsctrl reload || true
fi
if [ -x /usr/local/ols/bin/lswsctrl ]; then
  /usr/local/ols/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/ols/bin/lswsctrl reload || true
fi
if [ -f /var/run/reboot-required ]; then
  echo "UYARI: Kernel/sistem guncellemesi icin sunucuyu yeniden baslatmaniz gerekiyor."
fi`
			out, err := runBashWithLog(20*time.Minute, fullAptScript)
			d.appendUpdLog(tailString(out, 4000))
			if err != nil {
				d.appendUpdLog("HATA (APT Full Upgrade): " + err.Error())
			}
			for _, t := range []string{"phpmyadmin", "litespeed"} {
				runTarget(t)
			}
		} else {
			runTarget(target)
		}
		d.appendUpdLog("=== Guncelleme islemi tamamlandi! ===")
	}()

	return nil
}

func (d *LinuxDriver) RebootSystem() error {
	d.mu.RLock()
	running := d.updRunning
	d.mu.RUnlock()
	if running {
		return errors.New("guncelleme devam ederken sunucu yeniden baslatilamaz")
	}
	cmd := exec.Command("bash", "-c", "nohup sh -c 'sleep 2 && systemctl reboot' >/dev/null 2>&1 &")
	return cmd.Start()
}

func (d *LinuxDriver) ShutdownSystem() error {
	d.mu.RLock()
	running := d.updRunning
	d.mu.RUnlock()
	if running {
		return errors.New("guncelleme devam ederken sunucu kapatilamaz")
	}
	cmd := exec.Command("bash", "-c", "nohup sh -c 'sleep 2 && systemctl poweroff' >/dev/null 2>&1 &")
	return cmd.Start()
}
