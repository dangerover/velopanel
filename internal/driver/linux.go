package driver

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"velopanel/internal/store"
)

var supportedPHPVersions = []string{"7.4", "8.1", "8.2", "8.3", "8.4", "8.5", "8.6"}

type LinuxDriver struct {
	wwwRoot             string
	mu                  sync.RWMutex
	activeEngine        string
	hostnameCfg         store.HostnameConfig
	lsInstallRunning    bool
	lsInstallLog        strings.Builder
	olsInstallRunning   bool
	olsInstallLog       strings.Builder
	dnsInstallRunning   bool
	dnsInstallLog       strings.Builder
	secHardenRunning    bool
	secHardenLog        strings.Builder
	updCache            *UpdatesReport
	updRunning          bool
	updTarget           string
	updLog              strings.Builder
	phpInstallRunning   bool
	phpInstallVersion   string
	phpInstallLog       strings.Builder
	cacheInstallRunning bool
	cacheInstallService string
	cacheInstallLog     strings.Builder
	pgInstallRunning    bool
	pgInstallLog        strings.Builder
	mailInstallRunning  bool
	mailInstallLog      strings.Builder
	monMu               sync.RWMutex
	monStarted          bool
	monHistory          []TrafficPoint
	monInterfaces       []NetInterfaceStat
	monRxSec            float64
	monTxSec            float64
	monRxTotal          uint64
	monTxTotal          uint64
	monCPUPct           float64
	monMemPct           float64
	monMemUsedMB        uint64
	monMemTotalMB       uint64
}

func NewLinuxDriver(wwwRoot string) *LinuxDriver {
	d := &LinuxDriver{
		wwwRoot:      wwwRoot,
		activeEngine: "nginx",
	}
	d.startMonitorSampler()
	return d
}

func (d *LinuxDriver) Mode() string { return "linux" }

func runCmd(timeout time.Duration, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	if name == "su" || name == "runuser" {
		cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8"}
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		out := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		if err != nil {
			return out, fmt.Errorf("%s: %s", err.Error(), out)
		}
		return strings.TrimSpace(stdout.String()), nil
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		return "", fmt.Errorf("komut zaman asimina ugradi: %s", name)
	}
}

func (d *LinuxDriver) GetMetrics() (*SystemMetrics, error) {
	m := &SystemMetrics{
		CPUCores:  runtime.NumCPU(),
		Mode:      "linux",
		WebEngine: d.GetActiveEngine(),
	}

	if h, err := os.Hostname(); err == nil {
		m.Hostname = h
	}
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				m.OS = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
				break
			}
		}
	}
	if out, err := runCmd(3*time.Second, "uname", "-r"); err == nil {
		m.Kernel = strings.TrimSpace(out)
	}
	if out, err := runCmd(3*time.Second, "uname", "-m"); err == nil {
		m.Arch = strings.TrimSpace(out)
	}
	if out, err := runCmd(2*time.Second, "systemd-detect-virt"); err == nil {
		v := strings.TrimSpace(out)
		if v == "" || v == "none" {
			m.Virtualization = "Bare Metal"
		} else {
			m.Virtualization = strings.ToUpper(v)
		}
	} else {
		m.Virtualization = "Bare Metal"
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil && strings.TrimSpace(string(b)) != "" {
		m.Timezone = strings.TrimSpace(string(b))
	} else if out, err := runCmd(2*time.Second, "date", "+%Z (%z)"); err == nil {
		m.Timezone = strings.TrimSpace(out)
	}
	if out, err := runCmd(3*time.Second, "hostname", "-I"); err == nil {
		for _, f := range strings.Fields(out) {
			if strings.Contains(f, ":") {
				if m.IPv6Address == "" && !strings.HasPrefix(strings.ToLower(f), "fe80:") {
					m.IPv6Address = f
				}
			} else if m.IPAddress == "" {
				m.IPAddress = f
			}
		}
	}

	// CPU hardware specs (/proc/cpuinfo)
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) != 2 {
				continue
			}
			k := strings.TrimSpace(parts[0])
			v := strings.TrimSpace(parts[1])
			switch k {
			case "model name", "Hardware", "Processor":
				if m.CPUModel == "" && v != "" {
					m.CPUModel = v
				}
			case "cpu MHz":
				if m.CPUMHz == 0 {
					if mhz, err := strconv.ParseFloat(v, 64); err == nil {
						m.CPUMHz = float64(int(mhz*10)) / 10
					}
				}
			case "cache size":
				if m.CPUCache == "" && v != "" {
					m.CPUCache = v
				}
			}
			if m.CPUModel != "" && m.CPUMHz > 0 && m.CPUCache != "" {
				break
			}
		}
	}
	if m.CPUModel == "" {
		m.CPUModel = fmt.Sprintf("%d-Core %s Processor", m.CPUCores, m.Arch)
	}

	// Uptime
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			if f, err := strconv.ParseFloat(fields[0], 64); err == nil {
				m.UptimeSeconds = int64(f)
			}
		}
	}

	// Loadavg
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) >= 3 {
			m.Load1, _ = strconv.ParseFloat(fields[0], 64)
			m.Load5, _ = strconv.ParseFloat(fields[1], 64)
			m.Load15, _ = strconv.ParseFloat(fields[2], 64)
			if m.CPUCores > 0 {
				pct := (m.Load1 / float64(m.CPUCores)) * 100
				if pct > 100 {
					pct = 100
				}
				m.CPUPercent = float64(int(pct*10)) / 10
			}
		}
	}

	// Memory & Swap (/proc/meminfo)
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		var totalKB, availKB, buffersKB, cachedKB, swapTotalKB, swapFreeKB uint64
		for _, line := range strings.Split(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			val, _ := strconv.ParseUint(fields[1], 10, 64)
			switch fields[0] {
			case "MemTotal:":
				totalKB = val
			case "MemAvailable:":
				availKB = val
			case "Buffers:":
				buffersKB = val
			case "Cached:":
				cachedKB = val
			case "SwapTotal:":
				swapTotalKB = val
			case "SwapFree:":
				swapFreeKB = val
			}
		}
		if totalKB > 0 {
			usedKB := totalKB - availKB
			m.MemTotalMB = totalKB / 1024
			m.MemUsedMB = usedKB / 1024
			m.MemAvailMB = availKB / 1024
			m.MemCachedMB = (buffersKB + cachedKB) / 1024
			m.MemPercent = float64(int((float64(usedKB)/float64(totalKB))*1000)) / 10
		}
		if swapTotalKB > 0 {
			swapUsedKB := swapTotalKB - swapFreeKB
			m.SwapTotalMB = swapTotalKB / 1024
			m.SwapUsedMB = swapUsedKB / 1024
			m.SwapPercent = float64(int((float64(swapUsedKB)/float64(swapTotalKB))*1000)) / 10
		}
	}

	// Disk + Filesystem type
	if out, err := runCmd(3*time.Second, "df", "-T", "-B1", "/"); err == nil {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) >= 2 {
			fields := strings.Fields(lines[1])
			if len(fields) >= 5 {
				m.DiskFS = fields[1]
				tot, _ := strconv.ParseFloat(fields[2], 64)
				used, _ := strconv.ParseFloat(fields[3], 64)
				avail, _ := strconv.ParseFloat(fields[4], 64)
				if tot > 0 {
					gb := float64(1024 * 1024 * 1024)
					m.DiskTotalGB = float64(int((tot/gb)*10)) / 10
					m.DiskUsedGB = float64(int((used/gb)*10)) / 10
					m.DiskFreeGB = float64(int((avail/gb)*10)) / 10
					m.DiskPercent = float64(int((used/tot)*1000)) / 10
				}
			}
		}
	}

	// Services
	services := []struct{ unit, label string }{
		{"nginx", "Nginx Web Server"},
	}
	if d.isOpenLiteSpeedInstalled() {
		services = append(services, struct{ unit, label string }{"openlitespeed", "OpenLiteSpeed (Free)"})
	}
	if d.isLiteSpeedInstalled() {
		services = append(services, struct{ unit, label string }{"lsws", "LiteSpeed Enterprise"})
	}
	services = append(services, struct{ unit, label string }{"mariadb", "MariaDB Server"})
	if d.isPostgresInstalled() {
		services = append(services, struct{ unit, label string }{"postgresql", "PostgreSQL Server"})
	}
	if d.isRedisInstalled() {
		services = append(services, struct{ unit, label string }{"redis-server", "Redis Cache"})
	}
	if d.isMemcachedInstalled() {
		services = append(services, struct{ unit, label string }{"memcached", "Memcached"})
	}
	if d.isPostfixInstalled() {
		services = append(services, struct{ unit, label string }{"postfix", "Postfix SMTP"})
	}
	if d.isDovecotInstalled() {
		services = append(services, struct{ unit, label string }{"dovecot", "Dovecot IMAP/POP3"})
	}
	if d.isOpenDKIMInstalled() {
		services = append(services, struct{ unit, label string }{"opendkim", "OpenDKIM"})
	}
	if d.isPureFTPdInstalled() {
		services = append(services, struct{ unit, label string }{"pure-ftpd", "Pure-FTPd FTP Server"})
	}
	if d.isBINDInstalled() {
		services = append(services, struct{ unit, label string }{d.bindServiceName(), "BIND9 DNS Server"})
	}
	if _, err := runCmd(2*time.Second, "which", "fail2ban-client"); err == nil {
		services = append(services, struct{ unit, label string }{"fail2ban", "Fail2ban Security"})
	}
	for _, v := range supportedPHPVersions {
		if _, err := os.Stat(fmt.Sprintf("/etc/php/%s/fpm/php.ini", v)); err == nil {
			services = append(services, struct{ unit, label string }{
				unit:  fmt.Sprintf("php%s-fpm", v),
				label: fmt.Sprintf("PHP %s FPM", v),
			})
		}
	}
	for _, svc := range services {
		var active bool
		var status string
		if svc.unit == "lsws" {
			active = d.isLiteSpeedActive()
			if active {
				status = "active"
			} else {
				status = "inactive"
			}
		} else if svc.unit == "openlitespeed" {
			active = d.isOpenLiteSpeedActive()
			if active {
				status = "active"
			} else {
				status = "inactive"
			}
		} else {
			status, _ = runCmd(3*time.Second, "systemctl", "is-active", svc.unit)
			status = strings.TrimSpace(status)
			if status == "" {
				status = "unknown"
			}
			active = status == "active"
		}
		m.Services = append(m.Services, ServiceInfo{
			Name:   svc.unit,
			Label:  svc.label,
			Active: active,
			Status: status,
		})
	}

	return m, nil
}

func (d *LinuxDriver) isAllowedService(name string) bool {
	if name == "nginx" || name == "mariadb" || name == "postgresql" || name == "redis-server" || name == "memcached" || name == "postfix" || name == "dovecot" || name == "opendkim" || name == "lsws" || name == "openlitespeed" || name == "pure-ftpd" || name == "named" || name == "bind9" || name == "fail2ban" {
		return true
	}
	for _, v := range supportedPHPVersions {
		if name == fmt.Sprintf("php%s-fpm", v) {
			return true
		}
	}
	return false
}

func (d *LinuxDriver) RestartService(name string) error {
	if !d.isAllowedService(name) {
		return fmt.Errorf("izin verilmeyen servis: %s", name)
	}
	if name == "lsws" {
		return d.ControlLiteSpeed("restart")
	}
	if name == "openlitespeed" {
		return d.ControlOpenLiteSpeed("restart")
	}
	if name == "nginx" {
		if _, err := runCmd(10*time.Second, "nginx", "-t"); err != nil {
			return fmt.Errorf("nginx yapilandirma hatasi: %w", err)
		}
	}
	_, err := runCmd(20*time.Second, "systemctl", "restart", name)
	return err
}

func (d *LinuxDriver) nginxAvailPath(domain string) string {
	return fmt.Sprintf("/etc/nginx/sites-available/%s.conf", domain)
}

func (d *LinuxDriver) nginxEnabledPath(domain string) string {
	return fmt.Sprintf("/etc/nginx/sites-enabled/%s.conf", domain)
}

func (d *LinuxDriver) ProvisionSite(site *store.Site) error {
	if err := ValidateDomain(site.Domain); err != nil {
		return err
	}
	if err := ValidatePHPVersion(site.PHPVersion); err != nil {
		return err
	}
	if err := ensureTenant(site); err != nil {
		return err
	}
	docRoot := filepath.Join(site.RootDir, site.PublicSubdir)
	if err := os.MkdirAll(docRoot, 0755); err != nil {
		return err
	}
	if site.Preset == "nodejs" {
		if site.Node == nil {
			site.Node = &store.NodeConfig{
				Enabled:      true,
				Port:         3000,
				StartCommand: "node server.js",
				AutoStart:    true,
			}
		}
		appDir, err := resolveNodeAppDir(site)
		if err != nil {
			appDir = site.RootDir
		}
		if err := os.MkdirAll(appDir, 0755); err != nil {
			return err
		}
		pkgPath := filepath.Join(appDir, "package.json")
		srvPath := filepath.Join(appDir, "server.js")
		if _, err := os.Stat(pkgPath); os.IsNotExist(err) {
			_ = os.WriteFile(pkgPath, []byte(DefaultStarterNodePackageJSON(site.Domain)), 0644)
		}
		if _, err := os.Stat(srvPath); os.IsNotExist(err) {
			_ = os.WriteFile(srvPath, []byte(DefaultStarterNodeServerJS(site.Domain, site.Node.Port)), 0644)
		}
		if err := d.FixSitePermissions(site); err != nil {
			return err
		}
		if err := d.SyncNodeService(site, true); err != nil {
			// Continue writing vhost even if app fails initial start (user can inspect logs)
			_ = err
		}
		return d.UpdateSiteConfig(site)
	}
	indexPath := filepath.Join(docRoot, "index.php")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		if site.Preset == "static" {
			_ = os.WriteFile(filepath.Join(docRoot, "index.html"), []byte("<h1>"+site.Domain+" — VeloPanel</h1>"), 0644)
		} else {
			_ = os.WriteFile(indexPath, []byte(DefaultWelcomePHP(site.Domain)), 0644)
		}
	}
	if err := d.FixSitePermissions(site); err != nil {
		return err
	}
	return d.UpdateSiteConfig(site)
}

func (d *LinuxDriver) UpdateSiteConfig(site *store.Site) error {
	if err := ValidateDomain(site.Domain); err != nil {
		return err
	}
	if err := ensurePool(site); err != nil {
		return err
	}
	// If SSL is enabled, verify certificate exists before writing SSL directives
	if site.SSLEnabled {
		certPath := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", site.Domain)
		if _, err := os.Stat(certPath); err != nil {
			site.SSLEnabled = false
			site.ForceHTTPS = false
		}
	}
	// Keep engine vhost files in sync; reload whichever engine is active
	eng := d.GetActiveEngine()
	if eng == "openlitespeed" {
		_ = os.WriteFile(d.nginxAvailPath(site.Domain), []byte(RenderNginxConfig(site)), 0644)
		if d.isLiteSpeedInstalled() {
			_ = d.writeLiteSpeedVHost(site, false)
		}
		return d.writeSingleOLSVHost(site, true)
	}
	if eng == "litespeed" {
		_ = os.WriteFile(d.nginxAvailPath(site.Domain), []byte(RenderNginxConfig(site)), 0644)
		if d.isOpenLiteSpeedInstalled() {
			_ = d.writeSingleOLSVHost(site, false)
		}
		return d.writeLiteSpeedVHost(site, true)
	}
	if d.isLiteSpeedInstalled() {
		_ = d.writeLiteSpeedVHost(site, false)
	}
	if d.isOpenLiteSpeedInstalled() {
		_ = d.writeSingleOLSVHost(site, false)
	}
	cfg := RenderNginxConfig(site)
	return d.writeAndReloadNginx(site.Domain, cfg)
}

func (d *LinuxDriver) writeAndReloadNginx(domain, content string) error {
	avail := d.nginxAvailPath(domain)
	enabled := d.nginxEnabledPath(domain)

	var prev []byte
	hadPrev := false
	if b, err := os.ReadFile(avail); err == nil {
		prev = b
		hadPrev = true
	}

	if err := os.WriteFile(avail, []byte(content), 0644); err != nil {
		return err
	}
	if _, err := os.Lstat(enabled); os.IsNotExist(err) {
		if err := os.Symlink(avail, enabled); err != nil {
			return err
		}
	}

	if _, err := runCmd(15*time.Second, "nginx", "-t"); err != nil {
		// Rollback on syntax error
		if hadPrev {
			_ = os.WriteFile(avail, prev, 0644)
		} else {
			_ = os.Remove(enabled)
			_ = os.Remove(avail)
		}
		return fmt.Errorf("nginx yapilandirma dogrulamasi basarisiz: %w", err)
	}
	_, err := runCmd(15*time.Second, "systemctl", "reload", "nginx")
	return err
}

func (d *LinuxDriver) DeleteSite(site *store.Site, deleteFiles bool) error {
	if err := ValidateDomain(site.Domain); err != nil {
		return err
	}
	if site.Isolated {
		_ = ApplyTrafficLimit(site.ID, false)
		_ = tenantCommand("systemctl", "disable", "--now", fpmUnit(site))
	}
	_ = d.RemoveNodeService(site)
	_ = os.Remove(d.nginxEnabledPath(site.Domain))
	_ = os.Remove(d.nginxAvailPath(site.Domain))
	_ = os.Remove(d.lswsSitePath(site.Domain))
	_ = os.RemoveAll(filepath.Join(olsVHostsDir, site.Domain))
	switch d.GetActiveEngine() {
	case "litespeed":
		_ = d.ControlLiteSpeed("reload")
	case "openlitespeed":
		_ = d.ControlOpenLiteSpeed("reload")
	default:
		_, _ = runCmd(15*time.Second, "systemctl", "reload", "nginx")
	}

	if deleteFiles && site.RootDir != "" && strings.HasPrefix(filepath.Clean(site.RootDir), filepath.Clean(d.wwwRoot)+string(os.PathSeparator)) {
		if err := os.RemoveAll(site.RootDir); err != nil {
			return err
		}
	}
	return nil
}

func (d *LinuxDriver) GetNginxConfig(domain string) (string, error) {
	if err := ValidateDomain(domain); err != nil {
		return "", err
	}
	b, err := os.ReadFile(d.nginxAvailPath(domain))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (d *LinuxDriver) SaveNginxConfig(domain, content string) error {
	if err := ValidateDomain(domain); err != nil {
		return err
	}
	return d.writeAndReloadNginx(domain, content)
}

func (d *LinuxDriver) GetSiteLogs(domain, kind string, lines int) (string, error) {
	if err := ValidateDomain(domain); err != nil {
		return "", err
	}
	if lines <= 0 || lines > 1000 {
		lines = 150
	}
	suffix := "error.log"
	if kind == "access" {
		suffix = "access.log"
	}
	logPath := fmt.Sprintf("/var/log/nginx/%s.%s", domain, suffix)
	switch d.GetActiveEngine() {
	case "litespeed":
		logPath = fmt.Sprintf("/var/log/lsws/%s.%s", domain, suffix)
	case "openlitespeed":
		logPath = fmt.Sprintf("/var/log/ols/%s.%s", domain, suffix)
	}
	if _, err := os.Stat(logPath); os.IsNotExist(err) {
		return "(Henuz log kaydi bulunmuyor)", nil
	}
	out, err := runCmd(5*time.Second, "tail", "-n", strconv.Itoa(lines), logPath)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "" {
		return "(Log dosyasi bos)", nil
	}
	return out, nil
}

func (d *LinuxDriver) ClearSiteLogs(domain, kind string) error {
	if err := ValidateDomain(domain); err != nil {
		return err
	}
	suffix := "error.log"
	if kind == "access" {
		suffix = "access.log"
	}
	logPath := fmt.Sprintf("/var/log/nginx/%s.%s", domain, suffix)
	switch d.GetActiveEngine() {
	case "litespeed":
		logPath = fmt.Sprintf("/var/log/lsws/%s.%s", domain, suffix)
	case "openlitespeed":
		logPath = fmt.Sprintf("/var/log/ols/%s.%s", domain, suffix)
	}
	return os.WriteFile(logPath, []byte(""), 0644)
}

func (d *LinuxDriver) InstallWordPress(site *store.Site) error {
	docRoot := filepath.Join(site.RootDir, site.PublicSubdir)
	if err := os.MkdirAll(docRoot, 0755); err != nil {
		return err
	}
	tmpZip := filepath.Join(os.TempDir(), fmt.Sprintf("wp-%d.zip", time.Now().UnixNano()))
	defer os.Remove(tmpZip)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get("https://wordpress.org/latest.zip")
	if err != nil {
		return fmt.Errorf("WordPress indirilemedi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("WordPress indirme hatasi: HTTP %d", resp.StatusCode)
	}
	out, err := os.Create(tmpZip)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, resp.Body)
	out.Close()
	if err != nil {
		return err
	}

	tmpDir := filepath.Join(os.TempDir(), fmt.Sprintf("wp-extract-%d", time.Now().UnixNano()))
	defer os.RemoveAll(tmpDir)
	if _, err := SafeUnzip(tmpZip, tmpDir); err != nil {
		return fmt.Errorf("WordPress arsivi acilamadi: %w", err)
	}

	wpInner := filepath.Join(tmpDir, "wordpress")
	entries, err := os.ReadDir(wpInner)
	if err != nil {
		return err
	}
	// Remove default welcome index.php if present
	_ = os.Remove(filepath.Join(docRoot, "index.php"))
	for _, e := range entries {
		src := filepath.Join(wpInner, e.Name())
		dst := filepath.Join(docRoot, e.Name())
		_ = os.RemoveAll(dst)
		if err := os.Rename(src, dst); err != nil {
			// fallback copy via cp -a
			if _, cpErr := runCmd(30*time.Second, "cp", "-a", src, dst); cpErr != nil {
				return cpErr
			}
		}
	}
	return d.FixSitePermissions(site)
}

func (d *LinuxDriver) FixSitePermissions(site *store.Site) error {
	if site.Isolated {
		if filepath.Clean(site.RootDir) != filepath.Join(d.wwwRoot, site.Domain) {
			return errors.New("site path mismatch")
		}
		if fi, e := os.Lstat(site.RootDir); e != nil || !fi.IsDir() {
			return errors.New("invalid root directory")
		}
		if err := tenantCommand("chown", "-hR", RuntimeUser(site)+":www-data", site.RootDir); err != nil {
			return err
		}
		return os.Chmod(site.RootDir, 0750)
	}
	_, err := runCmd(20*time.Second, "chown", "-R", "www-data:www-data", site.RootDir)
	return err
}

// SSL (Let's Encrypt via Certbot Webroot)
func (d *LinuxDriver) IssueSSL(site *store.Site, email string) (*SSLResult, error) {
	if err := ValidateDomain(site.Domain); err != nil {
		return nil, err
	}
	docRoot := filepath.Join(site.RootDir, site.PublicSubdir)
	args := []string{
		"certonly", "--webroot", "-w", docRoot,
		"--non-interactive", "--agree-tos", "--keep-until-expiring",
		"-d", site.Domain,
	}
	if strings.TrimSpace(email) != "" {
		args = append(args, "-m", strings.TrimSpace(email))
	} else {
		args = append(args, "--register-unsafely-without-email")
	}
	for _, a := range site.Aliases {
		a = strings.TrimSpace(a)
		if a != "" && ValidateDomain(a) == nil {
			args = append(args, "-d", a)
		}
	}

	out, err := runCmd(90*time.Second, "certbot", args...)
	if err != nil {
		return nil, fmt.Errorf("Let's Encrypt SSL alinamadi (domain DNS kaydinin bu sunucuya yonlendiginden emin olun): %s", out)
	}

	site.SSLEnabled = true
	site.ForceHTTPS = true
	if err := d.UpdateSiteConfig(site); err != nil {
		return nil, err
	}

	info, _ := d.CheckSSLInfo(site.Domain)
	if info == nil {
		info = &SSLResult{Enabled: true, Issuer: "Let's Encrypt", Message: "SSL sertifikasi kuruldu"}
	} else {
		info.Message = "Let's Encrypt SSL sertifikasi basariyla kuruldu ve aktif edildi"
	}
	return info, nil
}

func (d *LinuxDriver) RenewSSL(domain string) (*SSLResult, error) {
	if err := ValidateDomain(domain); err != nil {
		return nil, err
	}
	out, err := runCmd(90*time.Second, "certbot", "renew", "--cert-name", domain, "--non-interactive")
	if err != nil {
		return nil, fmt.Errorf("SSL yenileme hatasi: %s", out)
	}
	switch d.GetActiveEngine() {
	case "litespeed":
		_ = d.ControlLiteSpeed("reload")
	case "openlitespeed":
		_ = d.ControlOpenLiteSpeed("reload")
	default:
		_, _ = runCmd(15*time.Second, "systemctl", "reload", "nginx")
	}
	info, _ := d.CheckSSLInfo(domain)
	if info == nil {
		info = &SSLResult{Enabled: true, Issuer: "Let's Encrypt"}
	}
	info.Message = "SSL sertifikasi yenilendi"
	return info, nil
}

func (d *LinuxDriver) RemoveSSL(site *store.Site) error {
	site.SSLEnabled = false
	site.ForceHTTPS = false
	site.SSLExpiresAt = ""
	site.SSLIssuer = ""
	return d.UpdateSiteConfig(site)
}

func (d *LinuxDriver) CheckSSLInfo(domain string) (*SSLResult, error) {
	certPath := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", domain)
	b, err := os.ReadFile(certPath)
	if err != nil {
		return &SSLResult{Enabled: false}, nil
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return &SSLResult{Enabled: false}, errors.New("sertifika okunamadi")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return &SSLResult{Enabled: false}, err
	}
	issuer := cert.Issuer.CommonName
	if len(cert.Issuer.Organization) > 0 {
		issuer = cert.Issuer.Organization[0]
	}
	return &SSLResult{
		Enabled:   true,
		Issuer:    issuer,
		ExpiresAt: cert.NotAfter.Format("2006-01-02"),
	}, nil
}

var lsphpVerRe = regexp.MustCompile(`^PHP\s+([0-9]+\.[0-9]+\.[0-9]+)`)

func detectLSPHPFullVersion(shortVer string) string {
	lsBin := fmt.Sprintf("/usr/local/lsws/lsphp%s/bin/lsphp", shortVer)
	if _, err := os.Stat(lsBin); err != nil {
		return ""
	}
	out, err := runCmd(3*time.Second, lsBin, "-v")
	if err != nil {
		return ""
	}
	firstLine := strings.TrimSpace(strings.Split(out, "\n")[0])
	if m := lsphpVerRe.FindStringSubmatch(firstLine); len(m) > 1 {
		return m[1]
	}
	return ""
}

// Multi-PHP
func (d *LinuxDriver) ListPHPVersions() ([]PHPVersionInfo, error) {
	var list []PHPVersionInfo
	for _, v := range supportedPHPVersions {
		iniPath := fmt.Sprintf("/etc/php/%s/fpm/php.ini", v)
		sockPath := fmt.Sprintf("/run/php/php%s-fpm.sock", v)
		info := PHPVersionInfo{
			Version:    v,
			SocketPath: sockPath,
			IniPath:    iniPath,
		}
		if _, err := os.Stat(iniPath); err == nil {
			info.Installed = true
			st, _ := runCmd(3*time.Second, "systemctl", "is-active", fmt.Sprintf("php%s-fpm", v))
			info.Active = strings.TrimSpace(st) == "active"
			info.Settings = parsePHPIni(iniPath)
			if vOut, err := runCmd(3*time.Second, fmt.Sprintf("php%s", v), "-r", "echo PHP_VERSION;"); err == nil {
				info.FullVersion = strings.TrimSpace(vOut)
			}
			if out, err := runCmd(4*time.Second, fmt.Sprintf("php%s", v), "-m"); err == nil {
				for _, line := range strings.Split(out, "\n") {
					line = strings.TrimSpace(line)
					if line != "" && !strings.HasPrefix(line, "[") {
						info.Extensions = append(info.Extensions, line)
					}
				}
			}
		}
		shortVer := strings.ReplaceAll(v, ".", "")
		info.LSPHPVersion = detectLSPHPFullVersion(shortVer)
		list = append(list, info)
	}
	return list, nil
}

func parsePHPIni(path string) PHPIni {
	ini := PHPIni{
		MemoryLimit:       "128M",
		UploadMaxFilesize: "2M",
		PostMaxSize:       "8M",
		MaxExecutionTime:  "30",
		MaxInputVars:      "1000",
		DisplayErrors:     "Off",
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ini
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || !strings.Contains(line, "=") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		switch k {
		case "memory_limit":
			ini.MemoryLimit = v
		case "upload_max_filesize":
			ini.UploadMaxFilesize = v
		case "post_max_size":
			ini.PostMaxSize = v
		case "max_execution_time":
			ini.MaxExecutionTime = v
		case "max_input_vars":
			ini.MaxInputVars = v
		case "display_errors":
			ini.DisplayErrors = v
		}
	}
	return ini
}

var iniSafeValRe = regexp.MustCompile(`^[a-zA-Z0-9_\-]{1,16}$`)

func (d *LinuxDriver) UpdatePHPIni(version string, ini PHPIni) error {
	if err := ValidatePHPVersion(version); err != nil {
		return err
	}
	iniPath := fmt.Sprintf("/etc/php/%s/fpm/php.ini", version)
	b, err := os.ReadFile(iniPath)
	if err != nil {
		return err
	}
	kv := map[string]string{
		"memory_limit":        ini.MemoryLimit,
		"upload_max_filesize": ini.UploadMaxFilesize,
		"post_max_size":       ini.PostMaxSize,
		"max_execution_time":  ini.MaxExecutionTime,
		"max_input_vars":      ini.MaxInputVars,
		"display_errors":      ini.DisplayErrors,
	}
	for k, v := range kv {
		if v != "" && !iniSafeValRe.MatchString(v) {
			return fmt.Errorf("gecersiz php.ini degeri (%s=%s)", k, v)
		}
	}

	content := string(b)
	for k, v := range kv {
		if v == "" {
			continue
		}
		re := regexp.MustCompile(`(?m)^;?\s*` + regexp.QuoteMeta(k) + `\s*=.*$`)
		if re.MatchString(content) {
			content = re.ReplaceAllString(content, fmt.Sprintf("%s = %s", k, v))
		} else {
			content += fmt.Sprintf("\n%s = %s\n", k, v)
		}
	}
	if err := os.WriteFile(iniPath, []byte(content), 0644); err != nil {
		return err
	}
	return d.RestartPHPFPM(version)
}

func (d *LinuxDriver) RestartPHPFPM(version string) error {
	if err := ValidatePHPVersion(version); err != nil {
		return err
	}
	_, err := runCmd(15*time.Second, "systemctl", "restart", fmt.Sprintf("php%s-fpm", version))
	return err
}

func (d *LinuxDriver) appendPHPInstallLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.phpInstallLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.phpInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) GetPHPInstallStatus() (*PHPInstallStatus, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return &PHPInstallStatus{
		Running: d.phpInstallRunning,
		Version: d.phpInstallVersion,
		Log:     d.phpInstallLog.String(),
	}, nil
}

func (d *LinuxDriver) InstallPHPVersion(version string) error {
	if err := ValidatePHPVersion(version); err != nil || version == "" || version == "none" {
		return fmt.Errorf("gecersiz PHP surumu: %q", version)
	}
	d.mu.Lock()
	if d.phpInstallRunning {
		cur := d.phpInstallVersion
		d.mu.Unlock()
		return fmt.Errorf("PHP %s kurulumu zaten devam ediyor", cur)
	}
	d.phpInstallRunning = true
	d.phpInstallVersion = version
	d.phpInstallLog.Reset()
	d.mu.Unlock()

	shortVer := strings.ReplaceAll(version, ".", "")
	installLSPHP := d.isLiteSpeedInstalled() || d.isOpenLiteSpeedInstalled()

	go func() {
		defer func() {
			d.mu.Lock()
			d.phpInstallRunning = false
			d.updCache = nil // Force Updates snapshot to refresh PHP versions
			d.mu.Unlock()
		}()

		d.appendPHPInstallLog(fmt.Sprintf("=== PHP %s (FPM + CLI + Eklentiler) kurulumu baslatiliyor ===", version))
		script := fmt.Sprintf(`set -u
export DEBIAN_FRONTEND=noninteractive
VER=%q
SHORT=%q
INSTALL_LSPHP=%t

apt-get update -qq || true

# Ensure Ondrej PHP PPA or Sury repository is available if php${VER}-fpm is missing
if ! apt-cache show "php${VER}-fpm" >/dev/null 2>&1; then
  echo "php${VER}-fpm paketi araniyor — ppa:ondrej/php yenileniyor..."
  apt-get install -y software-properties-common ca-certificates curl gnupg2 lsb-release || true
  LC_ALL=C.UTF-8 add-apt-repository -y ppa:ondrej/php || true
  apt-get update -qq || true
fi

if ! apt-cache show "php${VER}-fpm" >/dev/null 2>&1; then
  echo "Ondrej PPA uzerinde bulunamadi, packages.sury.org/php kontrol ediliyor..."
  if [ ! -f /etc/apt/sources.list.d/sury-php.list ]; then
    mkdir -p /etc/apt/keyrings
    curl -fsSL https://packages.sury.org/php/apt.gpg -o /etc/apt/keyrings/sury-php.gpg || true
    CODENAME=$(lsb_release -sc 2>/dev/null || echo noble)
    echo "deb [signed-by=/etc/apt/keyrings/sury-php.gpg] https://packages.sury.org/php/ ${CODENAME} main" > /etc/apt/sources.list.d/sury-php.list
    apt-get update -qq || true
  fi
fi

if ! apt-cache show "php${VER}-fpm" >/dev/null 2>&1; then
  echo "HATA: php${VER}-fpm paketi bu isletim sistemi deposunda henuz yayinlanmamis."
  exit 1
fi

echo "=== Core paketler kuruluyor: php${VER}-fpm php${VER}-cli php${VER}-common ==="
apt-get install -y "php${VER}-fpm" "php${VER}-cli" "php${VER}-common"

echo "=== Yaygin PHP ${VER} eklentileri kuruluyor ==="
for ext in mysql zip gd mbstring curl xml bcmath intl sqlite3 opcache; do
  if apt-cache show "php${VER}-${ext}" >/dev/null 2>&1; then
    apt-get install -y "php${VER}-${ext}" || true
  fi
done

INI="/etc/php/${VER}/fpm/php.ini"
if [ -f "$INI" ]; then
  sed -i 's/^;\?\s*memory_limit\s*=.*/memory_limit = 256M/' "$INI"
  sed -i 's/^;\?\s*upload_max_filesize\s*=.*/upload_max_filesize = 64M/' "$INI"
  sed -i 's/^;\?\s*post_max_size\s*=.*/post_max_size = 64M/' "$INI"
  sed -i 's/^;\?\s*max_execution_time\s*=.*/max_execution_time = 120/' "$INI"
  sed -i 's/^;\?\s*max_input_vars\s*=.*/max_input_vars = 3000/' "$INI"
fi

systemctl enable --now "php${VER}-fpm"
php${VER} -v

if [ "$INSTALL_LSPHP" = "true" ]; then
  echo "=== LiteSpeed/OpenLiteSpeed LSPHP ${SHORT} kontrol ediliyor ==="
  if [ ! -f /etc/apt/sources.list.d/lst_debian_repo.list ]; then
    wget -qO - https://rpms.litespeedtech.com/debian/enable_lst_debian_repo.sh | bash || true
    apt-get update -qq || true
  fi
  if apt-cache show "lsphp${SHORT}" >/dev/null 2>&1; then
    apt-get install -y "lsphp${SHORT}" "lsphp${SHORT}-common" "lsphp${SHORT}-mysql" "lsphp${SHORT}-curl" "lsphp${SHORT}-intl" || true
    apt-get install -y "lsphp${SHORT}-opcache" "lsphp${SHORT}-imagick" || true
    if [ -d "/usr/local/ols" ] && [ -d "/usr/local/lsws/lsphp${SHORT}" ]; then
      ln -sfn "/usr/local/lsws/lsphp${SHORT}" "/usr/local/ols/lsphp${SHORT}"
    fi
  else
    echo "Not: lsphp${SHORT} paketi LiteSpeed deposunda henuz mevcut degil, atlandi."
  fi
fi
echo "=== PHP ${VER} basariyla kuruldu ve aktif edildi! ==="
`, version, shortVer, installLSPHP)

		out, err := runBashWithLog(10*time.Minute, script)
		d.appendPHPInstallLog(tailString(out, 3500))
		if err != nil {
			d.appendPHPInstallLog("HATA: " + err.Error())
		}
	}()

	return nil
}

func (d *LinuxDriver) VerifySystemRootPassword(password string) bool {
	if password == "" || len(password) > 256 || strings.ContainsAny(password, "\r\n\x00") {
		return false
	}
	b, err := os.ReadFile("/etc/shadow")
	if err != nil {
		return false
	}
	var shadowHash string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "root:") {
			parts := strings.Split(line, ":")
			if len(parts) >= 2 {
				shadowHash = strings.TrimSpace(parts[1])
			}
			break
		}
	}
	// Reject empty, disabled, or locked root accounts ("!", "*", "!!", "!$...")
	if shadowHash == "" || strings.HasPrefix(shadowHash, "!") || strings.HasPrefix(shadowHash, "*") {
		return false
	}

	// Verify against libcrypt (supports Ubuntu 24.04 $y$ yescrypt, $6$ SHA512, $5$ SHA256, $2b$ bcrypt) via stdin only
	pyCode := `import ctypes, hmac, sys
data = sys.stdin.buffer.read().split(b"\n", 1)
if len(data) != 2:
    sys.exit(1)
h, p = data[0], data[1].rstrip(b"\r\n")
if not h or not p:
    sys.exit(1)
lib = ctypes.CDLL("libcrypt.so.1")
lib.crypt.argtypes = [ctypes.c_char_p, ctypes.c_char_p]
lib.crypt.restype = ctypes.c_char_p
res = lib.crypt(p, h)
sys.exit(0 if (res is not None and hmac.compare_digest(res, h)) else 1)
`
	cmd := exec.Command("python3", "-c", pyCode)
	cmd.Stdin = strings.NewReader(shadowHash + "\n" + password + "\n")
	return cmd.Run() == nil
}

func (d *LinuxDriver) ChangeSystemRootPassword(newPassword string) error {
	if len(newPassword) < 8 || len(newPassword) > 128 {
		return errors.New("yeni root sifresi 8 ile 128 karakter arasinda olmalidir")
	}
	if strings.ContainsAny(newPassword, "\r\n\x00") {
		return errors.New("sifre gecersiz kontrol karakteri iceriyor")
	}
	cmd := exec.Command("chpasswd")
	cmd.Stdin = strings.NewReader("root:" + newPassword + "\n")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("linux root sifresi degistirilemedi: %s (%w)", strings.TrimSpace(out.String()), err)
	}
	return nil
}

// MariaDB
func (d *LinuxDriver) execSQL(sql string) (string, error) {
	cmd := exec.Command("mariadb", "-u", "root", "-N", "-B")
	cmd.Stdin = strings.NewReader(sql)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("MariaDB hatasi: %s %s", err.Error(), strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func (d *LinuxDriver) CreateDatabase(dbName, username, password string) error {
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	if err := ValidateDBIdent(username); err != nil {
		return err
	}
	safePass := strings.ReplaceAll(password, "'", "")
	safePass = strings.ReplaceAll(safePass, "\\", "")
	sql := fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;\n"+
			"CREATE USER IF NOT EXISTS '%s'@'localhost' IDENTIFIED BY '%s';\n"+
			"ALTER USER '%s'@'localhost' IDENTIFIED BY '%s';\n"+
			"GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'localhost';\n"+
			"CREATE USER IF NOT EXISTS '%s'@'127.0.0.1' IDENTIFIED BY '%s';\n"+
			"ALTER USER '%s'@'127.0.0.1' IDENTIFIED BY '%s';\n"+
			"GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'127.0.0.1';\n"+
			"FLUSH PRIVILEGES;\n",
		dbName,
		username, safePass, username, safePass, dbName, username,
		username, safePass, username, safePass, dbName, username,
	)
	_, err := d.execSQL(sql)
	return err
}

func (d *LinuxDriver) ChangeDatabasePassword(dbName, username, password string) error {
	return d.CreateDatabase(dbName, username, password)
}

func (d *LinuxDriver) ExportDatabaseSQL(dbName string) ([]byte, error) {
	if err := ValidateDBIdent(dbName); err != nil {
		return nil, err
	}
	cmd := exec.Command("mariadb-dump", "-u", "root", "--single-transaction", "--routines", "--triggers", dbName)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("SQL yedekleme hatasi: %s %s", err.Error(), strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func (d *LinuxDriver) DeleteDatabase(dbName, username string) error {
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	sql := fmt.Sprintf("DROP DATABASE IF EXISTS `%s`;\n", dbName)
	if username != "" && ValidateDBIdent(username) == nil {
		sql += fmt.Sprintf("DROP USER IF EXISTS '%s'@'localhost';\nDROP USER IF EXISTS '%s'@'127.0.0.1';\n", username, username)
	}
	sql += "FLUSH PRIVILEGES;\n"
	_, err := d.execSQL(sql)
	return err
}

func (d *LinuxDriver) GetDatabaseStats() (map[string]DatabaseInfo, error) {
	res := make(map[string]DatabaseInfo)
	q := `SELECT table_schema,
		ROUND(IFNULL(SUM(data_length + index_length) / 1024 / 1024, 0), 2),
		COUNT(table_name)
		FROM information_schema.tables
		WHERE table_schema NOT IN ('information_schema','mysql','performance_schema','sys')
		GROUP BY table_schema;`
	out, err := d.execSQL(q)
	if err != nil {
		return res, nil
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) >= 3 {
			sz, _ := strconv.ParseFloat(fields[1], 64)
			tbl, _ := strconv.Atoi(fields[2])
			res[fields[0]] = DatabaseInfo{Name: fields[0], SizeMB: sz, Tables: tbl}
		}
	}
	return res, nil
}
