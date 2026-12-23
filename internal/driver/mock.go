package driver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"velopanel/internal/store"
)

type MockDriver struct {
	wwwRoot      string
	startTime    time.Time
	mu           sync.RWMutex
	activeEngine string
	hostname     string
	lsInstalled  bool
	lsActive     bool
	olsInstalled bool
	olsActive    bool
	stopped      map[string]bool
	lsSerial     string
	nginxConfs   map[string]string
	lsConfs      map[string]string
	olsConfs     map[string]string
	phpInis      map[string]PHPIni
	dbStats      map[string]DatabaseInfo
}

func NewMockDriver(wwwRoot string) *MockDriver {
	_ = os.MkdirAll(wwwRoot, 0755)
	inis := make(map[string]PHPIni)
	for _, v := range supportedPHPVersions {
		inis[v] = PHPIni{
			MemoryLimit:       "256M",
			UploadMaxFilesize: "64M",
			PostMaxSize:       "64M",
			MaxExecutionTime:  "120",
			MaxInputVars:      "3000",
			DisplayErrors:     "Off",
		}
	}
	return &MockDriver{
		wwwRoot:      wwwRoot,
		startTime:    time.Now(),
		activeEngine: "nginx",
		olsInstalled: true,
		stopped:      make(map[string]bool),
		nginxConfs:   make(map[string]string),
		lsConfs:      make(map[string]string),
		olsConfs:     make(map[string]string),
		phpInis:      inis,
		dbStats:      make(map[string]DatabaseInfo),
	}
}

func (m *MockDriver) Mode() string { return "mock" }

func (m *MockDriver) GetMetrics() (*SystemMetrics, error) {
	m.mu.RLock()
	eng := m.activeEngine
	host := m.hostname
	if host == "" {
		host = "velopanel-demo"
	}
	var services []ServiceInfo
	for _, svc := range m.installedServicesLocked() {
		active := !m.stopped[svc.unit]
		switch svc.unit {
		case "nginx":
			active = eng == "nginx"
		case "openlitespeed":
			active = m.olsActive
		case "lsws":
			active = m.lsActive
		}
		services = append(services, serviceInfo(svc, runningStatus(active), eng))
	}
	m.mu.RUnlock()
	return &SystemMetrics{
		Hostname:       host,
		OS:             "Demo Mode (" + runtime.GOOS + ")",
		Kernel:         runtime.GOARCH,
		Arch:           runtime.GOARCH,
		Virtualization: "KVM",
		Timezone:       "UTC",
		IPAddress:      "127.0.0.1",
		UptimeSeconds:  int64(time.Since(m.startTime).Seconds()) + 86400,
		CPUModel:       "AMD EPYC 7763 64-Core Processor",
		CPUCores:       runtime.NumCPU(),
		CPUMHz:         2445.4,
		CPUCache:       "512 KB",
		CPUPercent:     14.2,
		Load1:          0.42,
		Load5:          0.38,
		Load15:         0.31,
		MemTotalMB:     8192,
		MemUsedMB:      1840,
		MemAvailMB:     6352,
		MemCachedMB:    2450,
		MemPercent:     22.5,
		SwapTotalMB:    2048,
		SwapUsedMB:     64,
		SwapPercent:    3.1,
		DiskTotalGB:    100.0,
		DiskUsedGB:     18.4,
		DiskFreeGB:     81.6,
		DiskPercent:    18.4,
		DiskFS:         "ext4",
		Mode:           "mock",
		WebEngine:      eng,
		Services:       services,
	}, nil
}

func (m *MockDriver) installedServicesLocked() []serviceDef {
	list := []serviceDef{
		{"nginx", "Nginx Web Server"}, {"mariadb", "MariaDB Server"}, {"postgresql", "PostgreSQL Server"},
		{"redis-server", "Redis Cache"}, {"memcached", "Memcached"}, {"postfix", "Postfix SMTP"},
		{"dovecot", "Dovecot IMAP/POP3"}, {"opendkim", "OpenDKIM"}, {"pure-ftpd", "Pure-FTPd FTP Server"},
		{"named", "BIND9 DNS Server"}, {"fail2ban", "Fail2ban Security"},
	}
	if m.olsInstalled {
		list = append(list, serviceDef{"openlitespeed", "OpenLiteSpeed (Free)"})
	}
	if m.lsInstalled {
		list = append(list, serviceDef{"lsws", "LiteSpeed Enterprise"})
	}
	for _, v := range supportedPHPVersions {
		list = append(list, serviceDef{"php" + v + "-fpm", "PHP " + v + " FPM"})
	}
	return list
}

func (m *MockDriver) RestartService(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if name == "bind9" {
		name = "named"
	}
	if !canRestart(m.installedServicesLocked(), name, m.activeEngine) {
		return fmt.Errorf("izin verilmeyen servis: %s", name)
	}
	switch name {
	case "lsws":
		m.lsActive = true
	case "openlitespeed":
		m.olsActive = true
	default:
		delete(m.stopped, name)
	}
	return nil
}

func (m *MockDriver) controlUnits(action string, names ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch action {
	case "start", "stop", "restart":
		for _, name := range names {
			m.stopped[name] = action == "stop"
		}
	case "reload":
		if len(names) == 1 && names[0] == "named" && !m.stopped["named"] {
			return nil
		}
		return fmt.Errorf("reload unavailable")
	default:
		return fmt.Errorf("gecersiz servis islemi: %s", action)
	}
	return nil
}

func (m *MockDriver) ProvisionSite(site *store.Site) error {
	if err := ValidateDomain(site.Domain); err != nil {
		return err
	}
	docRoot := filepath.Join(site.RootDir, site.PublicSubdir)
	if err := os.MkdirAll(docRoot, 0755); err != nil {
		return err
	}
	indexPath := filepath.Join(docRoot, "index.php")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		_ = os.WriteFile(indexPath, []byte(DefaultWelcomePHP(site.Domain)), 0644)
	}
	return m.UpdateSiteConfig(site)
}

func (m *MockDriver) UpdateSiteConfig(site *store.Site) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nginxConfs[site.Domain] = RenderNginxConfig(site)
	m.lsConfs[site.Domain] = RenderLiteSpeedVHost(site)
	return nil
}

func (m *MockDriver) DeleteSite(site *store.Site, deleteFiles bool) error {
	m.mu.Lock()
	delete(m.nginxConfs, site.Domain)
	m.mu.Unlock()
	if deleteFiles && site.RootDir != "" {
		_ = os.RemoveAll(site.RootDir)
	}
	return nil
}

func (m *MockDriver) GetNginxConfig(domain string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if c, ok := m.nginxConfs[domain]; ok {
		return c, nil
	}
	return "# Demo Nginx config for " + domain + "\n", nil
}

func (m *MockDriver) SaveNginxConfig(domain, content string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nginxConfs[domain] = content
	return nil
}

func (m *MockDriver) GetSiteLogs(domain, kind string, lines int) (string, error) {
	now := time.Now().Format(time.RFC3339)
	if kind == "access" {
		return fmt.Sprintf("%s 127.0.0.1 GET / HTTP/2.0 200 1842 \"-\" \"VeloPanel-Demo\"\n", now), nil
	}
	return fmt.Sprintf("%s [notice] Demo modunda hata kaydi yok (%s)\n", now, domain), nil
}

func (m *MockDriver) ClearSiteLogs(domain, kind string) error { return nil }

func (m *MockDriver) InstallWordPress(site *store.Site) error {
	docRoot := filepath.Join(site.RootDir, site.PublicSubdir)
	_ = os.MkdirAll(docRoot, 0755)
	return os.WriteFile(filepath.Join(docRoot, "wp-config-sample.php"), []byte("<?php // WordPress Demo placeholder\n"), 0644)
}

func (m *MockDriver) FixSitePermissions(site *store.Site) error { return nil }

func (m *MockDriver) IssueSSL(site *store.Site, email string) (*SSLResult, error) {
	site.SSLEnabled = true
	site.ForceHTTPS = true
	exp := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	site.SSLExpiresAt = exp
	site.SSLIssuer = "Let's Encrypt (Demo)"
	_ = m.UpdateSiteConfig(site)
	return &SSLResult{
		Enabled:   true,
		Issuer:    "Let's Encrypt (Demo)",
		ExpiresAt: exp,
		Message:   "Demo SSL sertifikasi aktif edildi",
	}, nil
}

func (m *MockDriver) RenewSSL(domain string) (*SSLResult, error) {
	exp := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	return &SSLResult{Enabled: true, Issuer: "Let's Encrypt (Demo)", ExpiresAt: exp, Message: "Demo SSL yenilendi"}, nil
}

func (m *MockDriver) RemoveSSL(site *store.Site) error {
	site.SSLEnabled = false
	site.ForceHTTPS = false
	site.SSLExpiresAt = ""
	site.SSLIssuer = ""
	return m.UpdateSiteConfig(site)
}

func (m *MockDriver) CheckSSLInfo(domain string) (*SSLResult, error) {
	return &SSLResult{Enabled: false}, nil
}

func (m *MockDriver) ListPHPVersions() ([]PHPVersionInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	exts := []string{"bcmath", "curl", "gd", "intl", "mbstring", "mysqli", "opcache", "pdo_mysql", "sqlite3", "xml", "zip"}
	fullMap := map[string]string{
		"7.4": "7.4.33", "8.1": "8.1.34", "8.2": "8.2.36",
		"8.3": "8.3.37", "8.4": "8.4.28", "8.5": "8.5.14", "8.6": "8.6.1",
	}
	var list []PHPVersionInfo
	for _, v := range supportedPHPVersions {
		fv := fullMap[v]
		if fv == "" {
			fv = v + ".0"
		}
		list = append(list, PHPVersionInfo{
			Version:      v,
			FullVersion:  fv,
			LSPHPVersion: fv,
			Installed:    true,
			Active:       true,
			SocketPath:   fmt.Sprintf("/run/php/php%s-fpm.sock", v),
			IniPath:      fmt.Sprintf("/etc/php/%s/fpm/php.ini", v),
			Extensions:   exts,
			Settings:     m.phpInis[v],
		})
	}
	return list, nil
}

func (m *MockDriver) UpdatePHPIni(version string, ini PHPIni) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phpInis[version] = ini
	return nil
}

func (m *MockDriver) RestartPHPFPM(version string) error { return nil }

func (m *MockDriver) InstallPHPVersion(version string) error {
	if err := ValidatePHPVersion(version); err != nil || version == "" || version == "none" {
		return fmt.Errorf("gecersiz PHP surumu: %q", version)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.phpInis[version]; !ok {
		m.phpInis[version] = PHPIni{
			MemoryLimit:       "256M",
			UploadMaxFilesize: "64M",
			PostMaxSize:       "64M",
			MaxExecutionTime:  "120",
			MaxInputVars:      "3000",
			DisplayErrors:     "Off",
		}
	}
	return nil
}

func (m *MockDriver) GetPHPInstallStatus() (*PHPInstallStatus, error) {
	return &PHPInstallStatus{Running: false}, nil
}

func (m *MockDriver) CreateDatabase(dbName, username, password string) error {
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	if err := ValidateDBIdent(username); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dbStats[dbName] = DatabaseInfo{Name: dbName, SizeMB: 0.05, Tables: 0}
	return nil
}

func (m *MockDriver) ChangeDatabasePassword(dbName, username, password string) error {
	return ValidateDBIdent(username)
}

func (m *MockDriver) ExportDatabaseSQL(dbName string) ([]byte, error) {
	return []byte("-- VeloPanel Demo SQL Dump for " + dbName + "\n"), nil
}

func (m *MockDriver) DeleteDatabase(dbName, username string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.dbStats, dbName)
	return nil
}

func (m *MockDriver) GetDatabaseStats() (map[string]DatabaseInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]DatabaseInfo, len(m.dbStats))
	for k, v := range m.dbStats {
		out[k] = v
	}
	return out, nil
}

func (m *MockDriver) SetActiveEngine(engine string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lsActive = engine == "litespeed" && m.lsInstalled
	m.olsActive = engine == "openlitespeed" && m.olsInstalled
	switch engine {
	case "litespeed", "openlitespeed":
		m.activeEngine = engine
	default:
		m.activeEngine = "nginx"
	}
}

func (m *MockDriver) GetActiveEngine() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.activeEngine == "" {
		return "nginx"
	}
	return m.activeEngine
}

func (m *MockDriver) GetLiteSpeedStatus() (*LiteSpeedStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	lType := "missing"
	lStatus := "Kurulu degil"
	if m.lsInstalled {
		if m.lsSerial == "TRIAL" {
			lType = "trial"
			lStatus = "Aktif (15 Gunluk Enterprise Deneme - Demo)"
		} else {
			lType = "enterprise"
			lStatus = "Aktif (LiteSpeed Enterprise Lisansli - Demo)"
		}
	}
	return &LiteSpeedStatus{
		NginxStatus:   runningStatus(m.activeEngine == "nginx"),
		Installed:     m.lsInstalled,
		Active:        m.lsActive,
		WebEngine:     m.activeEngine,
		Version:       "LiteSpeed/6.3.4 Enterprise (Demo)",
		Edition:       "Enterprise",
		LicenseStatus: lStatus,
		LicenseType:   lType,
		SerialMasked:  MaskSerial(m.lsSerial),
		WebAdminPort:  7080,
		QUICEnabled:   true,
		LSPHPVersions: supportedPHPVersions,
	}, nil
}

func (m *MockDriver) InstallLiteSpeed(serial, adminPass string, installLSPHP bool) error {
	if err := ValidateLiteSpeedSerial(serial); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lsInstalled = true
	m.lsSerial = serial
	return nil
}

func (m *MockDriver) ApplyLiteSpeedLicense(serial string) (string, error) {
	if err := ValidateLiteSpeedSerial(serial); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lsSerial = serial
	return "Demo: LiteSpeed Enterprise lisans anahtari kaydedildi ve aktif edildi.", nil
}

func (m *MockDriver) VerifyLiteSpeedLicense() (string, error) {
	return "Demo: LiteSpeed Web Server Enterprise license verified OK (HTTP/3 QUIC + LSCache enabled).", nil
}

func (m *MockDriver) MigrateLiteSpeedLicense() (string, error) {
	return "Demo: LiteSpeed Enterprise lisansi baska sunucuya tasinmak uzere serbest birakildi.", nil
}

func (m *MockDriver) ControlLiteSpeed(action string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.lsInstalled {
		return fmt.Errorf("web server not installed")
	}
	switch action {
	case "start", "restart", "stop", "reload":
		m.lsActive = action != "stop"
	default:
		return fmt.Errorf("invalid action")
	}
	return nil
}

func (m *MockDriver) SwitchWebEngine(engine string, sites []store.Site) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch engine {
	case "litespeed":
		if !m.lsInstalled {
			return fmt.Errorf("Once LiteSpeed Enterprise kurulumunu tamamlayin")
		}
		m.activeEngine = "litespeed"
		m.lsActive = true
		m.olsActive = false
	case "openlitespeed":
		if !m.olsInstalled {
			return fmt.Errorf("Once OpenLiteSpeed kurulumunu tamamlayin")
		}
		m.activeEngine = "openlitespeed"
		m.olsActive = true
		m.lsActive = false
	default:
		m.activeEngine = "nginx"
		m.lsActive = false
		m.olsActive = false
	}
	return nil
}

func (m *MockDriver) GetOpenLiteSpeedStatus() (*OpenLiteSpeedStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return &OpenLiteSpeedStatus{
		Installed:     m.olsInstalled,
		Active:        m.olsActive,
		WebEngine:     m.activeEngine,
		Version:       "LiteSpeed/1.9.5 Open (Demo)",
		WebAdminPort:  7081,
		QUICEnabled:   true,
		LSPHPVersions: supportedPHPVersions,
	}, nil
}

func (m *MockDriver) InstallOpenLiteSpeed(adminPass string, installLSPHP bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.olsInstalled = true
	return nil
}

func (m *MockDriver) ControlOpenLiteSpeed(action string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.olsInstalled {
		return fmt.Errorf("web server not installed")
	}
	switch action {
	case "start", "restart", "stop", "reload":
		m.olsActive = action != "stop"
	default:
		return fmt.Errorf("invalid action")
	}
	return nil
}

func (m *MockDriver) SyncOpenLiteSpeedSites(sites []store.Site, reload bool) error { return nil }

func (m *MockDriver) GetOLSVHostConfig(domain string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if c, ok := m.olsConfs[domain]; ok {
		return c, nil
	}
	return "# Demo OpenLiteSpeed VHost for " + domain + "\n", nil
}

func (m *MockDriver) SaveOLSVHostConfig(domain, content string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.olsConfs[domain] = content
	return nil
}

func (m *MockDriver) GetLiteSpeedVHostConfig(domain string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if c, ok := m.lsConfs[domain]; ok {
		return c, nil
	}
	return "# Demo LiteSpeed Enterprise VHost for " + domain + "\n", nil
}

func (m *MockDriver) SaveLiteSpeedVHostConfig(domain, content string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lsConfs[domain] = content
	return nil
}

func (m *MockDriver) SyncCronJobs(jobs []store.CronJob) error {
	return nil
}

func (m *MockDriver) RunCronJobNow(job store.CronJob) (string, error) {
	return fmt.Sprintf("[Demo] Cron basariyla calistirildi (%s): %s", job.User, job.Command), nil
}

func (m *MockDriver) GetCronJobLog(jobID string, lines int) (string, error) {
	return fmt.Sprintf("[Demo] %s icin son calistirma basarili.", jobID), nil
}

func (m *MockDriver) GetUpdatesStatus() (*UpdatesReport, error) {
	return m.CheckUpdates()
}

func (m *MockDriver) CheckUpdates() (*UpdatesReport, error) {
	return &UpdatesReport{
		CheckedAt:      time.Now().Format("2006-01-02 15:04:05"),
		OSPrettyName:   "Ubuntu 24.04.3 LTS",
		RunningKernel:  "6.8.0-51-generic",
		RebootRequired: false,
		TotalAvailable: 3,
		Components: []ComponentUpdate{
			{ID: "linux", Name: "Linux OS & System Packages", Installed: true, CurrentVersion: "Ubuntu 24.04.3 LTS", LatestVersion: "2 package update(s)", UpdateAvailable: true, Packages: []string{"openssl → 3.0.13-0ubuntu3.5", "ca-certificates → 20240203"}, Detail: "APT security patches, libraries, OpenSSL, systemd & core OS packages"},
			{ID: "kernel", Name: "Linux Kernel", Installed: true, CurrentVersion: "6.8.0-51-generic", LatestVersion: "6.8.0-55-generic", UpdateAvailable: true, Packages: []string{"linux-image-6.8.0-55-generic → 6.8.0-55.57", "linux-headers-6.8.0-55-generic → 6.8.0-55.57"}, Detail: "Linux kernel image, modules, headers & initramfs (reboot activates new kernel)"},
			{ID: "php", Name: "Multi-PHP & LSPHP", Installed: true, CurrentVersion: "7.4.33, 8.1.32, 8.2.28, 8.3.37, 8.4.28, 8.5.14, 8.6.1", LatestVersion: "1 package update(s)", UpdateAvailable: true, Packages: []string{"php8.5-fpm → 8.5.14-1+ubuntu24.04.1"}, Detail: "Ondrej/Sury PHP-FPM (7.4–8.6) & LiteSpeed LSPHP packages"},
			{ID: "mariadb", Name: "MariaDB Database", Installed: true, CurrentVersion: "10.11.14", LatestVersion: "10.11.14", UpdateAvailable: false},
			{ID: "phpmyadmin", Name: "phpMyAdmin", Installed: true, CurrentVersion: "5.2.2", LatestVersion: "5.2.2", UpdateAvailable: false},
			{ID: "litespeed", Name: "LiteSpeed Enterprise (LSWS)", Installed: m.lsInstalled, CurrentVersion: "6.3.8", LatestVersion: "6.3.8", UpdateAvailable: false},
			{ID: "nginx", Name: "Nginx Web Server", Installed: true, CurrentVersion: "1.24.0", LatestVersion: "1.24.0", UpdateAvailable: false},
		},
	}, nil
}

func (m *MockDriver) ApplyUpdate(target string) error {
	return nil
}

func (m *MockDriver) RebootSystem() error {
	return nil
}

func (m *MockDriver) ShutdownSystem() error {
	return nil
}

func (m *MockDriver) VerifySystemRootPassword(password string) bool {
	return false
}

func (m *MockDriver) ChangeSystemRootPassword(newPassword string) error {
	if len(newPassword) < 8 {
		return errors.New("yeni root sifresi en az 8 karakter olmalidir")
	}
	return nil
}

func (m *MockDriver) EnsureAutoSSLSystemHook() error {
	return nil
}

func (m *MockDriver) RenewAllSSL() (string, error) {
	return "[Demo] Tum SSL sertifikalari kontrol edildi; suresi yaklasan sertifikalar yenilendi.", nil
}

func (m *MockDriver) GetServerPublicIP() string {
	return "127.0.0.1"
}

func (m *MockDriver) GetLiveMonitor() (*LiveMonitorReport, error) {
	now := time.Now()
	hist := make([]TrafficPoint, 0, 20)
	for i := 19; i >= 0; i-- {
		t := now.Add(-time.Duration(i*2) * time.Second)
		hist = append(hist, TrafficPoint{
			Time:       t.Format("15:04:05"),
			RxBytesSec: float64(45000 + ((i * 17321) % 180000)),
			TxBytesSec: float64(120000 + ((i * 29413) % 420000)),
			CPUPercent: 12.5 + float64(i%7),
			MemPercent: 27.4,
		})
	}
	last := hist[len(hist)-1]
	return &LiveMonitorReport{
		Timestamp:    now.Format("15:04:05"),
		CPUPercent:   last.CPUPercent,
		MemUsedMB:    1120,
		MemTotalMB:   4096,
		MemPercent:   27.4,
		RxBytesSec:   last.RxBytesSec,
		TxBytesSec:   last.TxBytesSec,
		RxTotalBytes: 2450 * 1024 * 1024,
		TxTotalBytes: 8120 * 1024 * 1024,
		Interfaces: []NetInterfaceStat{
			{Name: "eth0", RxBytesSec: last.RxBytesSec, TxBytesSec: last.TxBytesSec, RxTotal: 2450 * 1024 * 1024, TxTotal: 8120 * 1024 * 1024},
		},
		History: hist,
		Software: []SoftwareUsage{
			{Name: "MariaDB Server", Key: "mariadb", Category: "db", User: "mysql", Instances: 1, CPUPercent: 1.8, MemMB: 215.4, MemPercent: 5.3},
			{Name: "LiteSpeed Enterprise", Key: "litespeed", Category: "web", User: "www-data", Instances: 3, CPUPercent: 2.4, MemMB: 58.2, MemPercent: 1.4},
			{Name: "LSPHP (LiteSpeed PHP)", Key: "lsphp", Category: "php", User: "www-data", Instances: 4, CPUPercent: 4.1, MemMB: 96.5, MemPercent: 2.4},
			{Name: "VeloPanel", Key: "velopanel", Category: "panel", User: "root", Instances: 1, CPUPercent: 0.2, MemMB: 8.4, MemPercent: 0.2},
		},
		TopProcesses: []ProcessUsage{
			{PID: 1042, User: "www-data", Name: "LSPHP (LiteSpeed PHP)", Command: "lsphp83: /var/www/site/index.php", CPUPercent: 3.2, MemMB: 34.5, MemPercent: 0.8},
			{PID: 812, User: "mysql", Name: "MariaDB Server", Command: "/usr/sbin/mariadbd", CPUPercent: 1.8, MemMB: 215.4, MemPercent: 5.3},
			{PID: 950, User: "www-data", Name: "LiteSpeed Enterprise", Command: "litespeed (lshttpd - #01)", CPUPercent: 1.4, MemMB: 21.0, MemPercent: 0.5},
		},
	}, nil
}

func (m *MockDriver) GetFTPStatus() (*FTPStatus, error) {
	return &FTPStatus{
		Installed:    true,
		Active:       true,
		Host:         "127.0.0.1",
		Port:         21,
		PassiveRange: "30000-30500",
		TLSEnabled:   true,
	}, nil
}

func (m *MockDriver) CreateFTPAccount(username, password, directory, owner string) error {
	return ValidateFTPUsername(username)
}

func (m *MockDriver) ChangeFTPPassword(username, password string) error {
	return ValidateFTPUsername(username)
}

func (m *MockDriver) DeleteFTPAccount(username string) error {
	return nil
}

func (m *MockDriver) GetDNSStatus() (*DNSStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return &DNSStatus{
		Installed:  true,
		Active:     !m.stopped["named"],
		Version:    "BIND 9.18.30-Ubuntu (Mock)",
		ServerIP:   "127.0.0.1",
		Port53Open: !m.stopped["named"],
	}, nil
}

func (m *MockDriver) InstallDNSServer() error { return nil }

func (m *MockDriver) ControlDNSServer(action string) error {
	return m.controlUnits(action, "named")
}

func (m *MockDriver) SyncDNSZones(zones []store.DNSZone) error { return nil }

func (m *MockDriver) LookupDNS(domain, recordType, server string) (string, error) {
	if err := ValidateDomain(domain); err != nil {
		return "", err
	}
	if recordType == "" {
		recordType = "A"
	}
	return fmt.Sprintf(";; Mock dig @%s %s %s\n%s.\t3600\tIN\t%s\t127.0.0.1\n;; Query time: 1 msec\n", server, domain, recordType, domain, recordType), nil
}

func (m *MockDriver) GetSecurityStatus() (*SecurityReport, error) {
	return &SecurityReport{
		Score:              95,
		UFWInstalled:       true,
		UFWActive:          true,
		Fail2banInstalled:  true,
		Fail2banActive:     true,
		SSHPort:            "22",
		SSHPasswordAuth:    "no",
		SSHPermitRoot:      "prohibit-password",
		UnattendedUpgrades: true,
		SysctlHardened:     true,
		FirewallRules: []FirewallRule{
			{Index: 1, To: "22/tcp", Action: "ALLOW IN", From: "Anywhere"},
			{Index: 2, To: "80/tcp", Action: "ALLOW IN", From: "Anywhere"},
			{Index: 3, To: "443", Action: "ALLOW IN", From: "Anywhere"},
			{Index: 4, To: "53", Action: "ALLOW IN", From: "Anywhere"},
			{Index: 5, To: "8080/tcp", Action: "ALLOW IN", From: "Anywhere"},
		},
		Jails: []Fail2banJail{
			{Name: "sshd", CurrentlyFailed: 0, CurrentlyBanned: 0, TotalBanned: 4, BannedIPs: []string{}},
			{Name: "pure-ftpd", CurrentlyFailed: 0, CurrentlyBanned: 0, TotalBanned: 1, BannedIPs: []string{}},
		},
		Checks: []SecurityCheck{
			{ID: "ufw", Title: "UFW Firewall", Status: "ok", Detail: "Active (5 rules)"},
			{ID: "fail2ban", Title: "Fail2ban Intrusion Prevention", Status: "ok", Detail: "Active (2 jails)"},
			{ID: "sysctl", Title: "Kernel Network Hardening (sysctl)", Status: "ok", Detail: "Active"},
			{ID: "panel_http", Title: "VeloPanel Auth & HTTP Hardening", Status: "ok", Detail: "CSP, CSRF, brute-force lockout active"},
		},
	}, nil
}

func (m *MockDriver) AddFirewallRule(port, proto, action, fromIP string) error { return nil }
func (m *MockDriver) DeleteFirewallRule(index int) error                       { return nil }
func (m *MockDriver) BanIP(ip, jail string) error                              { return nil }
func (m *MockDriver) UnbanIP(ip, jail string) error                            { return nil }
func (m *MockDriver) ApplySecurityHardening() (string, error) {
	return "Mock security hardening applied successfully.", nil
}

func (m *MockDriver) CreateSiteBackup(site store.Site, dbNames []string, includeFiles, includeDB bool) (*BackupArchiveResult, error) {
	dir := filepath.Join(os.TempDir(), "velopanel-mock-backups")
	_ = os.MkdirAll(dir, 0700)
	fn := fmt.Sprintf("%s_%s.tar.gz", site.Domain, time.Now().Format("20060102-150405"))
	fp := filepath.Join(dir, fn)
	_ = os.WriteFile(fp, []byte("mock-velopanel-backup:"+site.Domain), 0600)
	return &BackupArchiveResult{
		Filename:       fn,
		FilePath:       fp,
		SizeBytes:      1024 * 1024 * 4,
		DatabaseNames:  dbNames,
		IncludesConfig: true,
	}, nil
}

func (m *MockDriver) CreateFullBackup(sites []store.Site, dbs []store.Database, dataDir string) (*BackupArchiveResult, error) {
	dir := filepath.Join(os.TempDir(), "velopanel-mock-backups")
	_ = os.MkdirAll(dir, 0700)
	fn := fmt.Sprintf("velopanel-full_%s.tar.gz", time.Now().Format("20060102-150405"))
	fp := filepath.Join(dir, fn)
	_ = os.WriteFile(fp, []byte("mock-velopanel-full-backup"), 0600)
	var names []string
	for _, d := range dbs {
		names = append(names, d.Name)
	}
	return &BackupArchiveResult{
		Filename:       fn,
		FilePath:       fp,
		SizeBytes:      1024 * 1024 * 18,
		DatabaseNames:  names,
		IncludesConfig: true,
	}, nil
}

func (m *MockDriver) RestoreSiteBackup(filePath string, site store.Site, restoreFiles, restoreDB bool) (string, error) {
	return fmt.Sprintf("Mock restore completed for %s (files=%v, db=%v)", site.Domain, restoreFiles, restoreDB), nil
}

func (m *MockDriver) RestoreFullBackup(filePath string, sites []store.Site, restoreFiles, restoreDB bool) (string, error) {
	return fmt.Sprintf("Mock full server restore completed (%d sites, files=%v, db=%v)", len(sites), restoreFiles, restoreDB), nil
}

func (m *MockDriver) RestoreUploadedFile(filePath, origFilename string, site store.Site, dbName string, restoreFiles, restoreDB bool) (string, error) {
	return fmt.Sprintf("Mock uploaded backup restore completed for %s (%s, db=%s)", site.Domain, origFilename, dbName), nil
}

func (m *MockDriver) DeleteBackupFile(filePath string) error {
	_ = os.Remove(filePath)
	return nil
}

func (m *MockDriver) GetBackupStorageStats() (*BackupStorageStats, error) {
	return &BackupStorageStats{
		Dir:       "/var/backups/velopanel (mock)",
		UsedBytes: 1024 * 1024 * 22,
		FreeBytes: 1024 * 1024 * 1024 * 45,
		FileCount: 2,
	}, nil
}

func (m *MockDriver) TestRemoteSSHBackup(cfg store.RemoteSSHBackupConfig) (*RemoteSSHTestResult, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, errors.New("remote SSH host is required")
	}
	return &RemoteSSHTestResult{
		OK:            true,
		Hostname:      cfg.Host,
		RemoteDir:     cfg.RemoteDir,
		DiskFree:      "120G free",
		ExistingFiles: 1,
		Message:       "Mock SSH connection verified",
	}, nil
}

func (m *MockDriver) UploadAndPruneRemoteSSHBackup(cfg store.RemoteSSHBackupConfig, localFilePath, targetPrefix string) (*RemoteSSHUploadResult, error) {
	return &RemoteSSHUploadResult{
		RemotePath:  filepath.ToSlash(filepath.Join(cfg.RemoteDir, filepath.Base(localFilePath))),
		SizeBytes:   1024 * 1024 * 4,
		PrunedFiles: []string{targetPrefix + "_previous.tar.gz"},
		Message:     "Mock remote upload + previous backup pruned",
	}, nil
}

func (m *MockDriver) ListRemoteSSHBackups(cfg store.RemoteSSHBackupConfig) ([]RemoteSSHBackupFile, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, errors.New("remote SSH host is required")
	}
	return []RemoteSSHBackupFile{
		{Filename: "example.com_20261222-030000.tar.gz", SizeBytes: 1024 * 1024 * 8, ModifiedAt: time.Now().Format(time.RFC3339)},
	}, nil
}

func (m *MockDriver) DownloadRemoteSSHBackup(cfg store.RemoteSSHBackupConfig, filename string) (string, int64, error) {
	dir := filepath.Join(os.TempDir(), "velopanel-mock-backups")
	_ = os.MkdirAll(dir, 0700)
	fp := filepath.Join(dir, filepath.Base(filename))
	_ = os.WriteFile(fp, []byte("mock-remote-backup:"+filename), 0600)
	return fp, 1024 * 1024 * 8, nil
}

func (m *MockDriver) EnsureDefaultVHost(sites []store.Site) error { return nil }

func (m *MockDriver) SetHostnameConfig(cfg store.HostnameConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hostname = cfg.Domain
}

func (m *MockDriver) GetHostnameStatus(cfg store.HostnameConfig) (*HostnameStatus, error) {
	sysHost := "velopanel-demo"
	if cfg.Domain != "" {
		sysHost = cfg.Domain
	}
	st := &HostnameStatus{
		SystemHostname: sysHost,
		ServerIP:       "127.0.0.1",
		Domain:         cfg.Domain,
		DNSResolvedIPs: []string{"127.0.0.1"},
		DNSReady:       cfg.Domain != "",
		SSLEnabled:     cfg.SSLEnabled,
		ForceHTTPS:     cfg.ForceHTTPS,
		SSLIssuer:      cfg.SSLIssuer,
		SSLExpiresAt:   cfg.SSLExpiresAt,
		Email:          cfg.Email,
		SyncPureFTPd:   cfg.SyncPureFTPd,
		ActiveEngine:   m.GetActiveEngine(),
		UpdatedAt:      cfg.UpdatedAt,
	}
	st.setPanelURLs()
	return st, nil
}

func (m *MockDriver) ConfigureHostname(cfg store.HostnameConfig, sites []store.Site) error {
	if cfg.Domain != "" {
		if err := ValidateDomain(cfg.Domain); err != nil {
			return err
		}
	}
	m.SetHostnameConfig(cfg)
	return nil
}

func (m *MockDriver) IssueHostnameSSL(cfg *store.HostnameConfig, sites []store.Site, email string) (*SSLResult, error) {
	if err := ValidateDomain(cfg.Domain); err != nil {
		return nil, err
	}
	exp := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	cfg.SSLEnabled = true
	cfg.ForceHTTPS = true
	cfg.SSLIssuer = "Let's Encrypt (Demo)"
	cfg.SSLExpiresAt = exp
	return &SSLResult{Enabled: true, Issuer: cfg.SSLIssuer, ExpiresAt: exp, Message: "Demo hostname SSL issued"}, nil
}

func (m *MockDriver) RenewHostnameSSL(cfg *store.HostnameConfig) (*SSLResult, error) {
	exp := time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	cfg.SSLExpiresAt = exp
	return &SSLResult{Enabled: true, Issuer: "Let's Encrypt (Demo)", ExpiresAt: exp, Message: "Demo hostname SSL renewed"}, nil
}

func (m *MockDriver) RemoveHostnameSSL(cfg *store.HostnameConfig, sites []store.Site) error {
	cfg.SSLEnabled = false
	cfg.ForceHTTPS = false
	cfg.SSLIssuer = ""
	cfg.SSLExpiresAt = ""
	return nil
}

func (m *MockDriver) GetNodeStatus(site *store.Site) (*NodeAppStatus, error) {
	port := 3000
	if site.Node != nil && site.Node.Port > 0 {
		port = site.Node.Port
	}
	active := site.Preset == "nodejs" && (site.Node == nil || site.Node.Enabled)
	state := "inactive"
	if active {
		state = "active"
	}
	return &NodeAppStatus{
		Runtime: NodeRuntimeInfo{
			Installed:   true,
			NodeVersion: "v20.18.0",
			NPMVersion:  "10.8.2",
			NodePath:    "/usr/bin/node",
			NPMPath:     "/usr/bin/npm",
		},
		ServiceName: NodeServiceName(site.Domain),
		Active:      active,
		State:       state,
		Enabled:     active,
		PID:         4210,
		MemoryMB:    48.6,
		Uptime:      time.Now().Add(-3 * time.Hour).Format("Mon 2006-01-02 15:04:05 UTC"),
		Port:        port,
		PortOpen:    active,
		AppDir:      site.RootDir,
		HasPkgJSON:  true,
		Scripts:     []string{"build", "dev", "start"},
	}, nil
}

func (m *MockDriver) SyncNodeService(site *store.Site, startNow bool) error {
	if site.Node != nil {
		return ValidateNodeConfig(site.Node)
	}
	return nil
}

func (m *MockDriver) RemoveNodeService(site *store.Site) error {
	return nil
}

func (m *MockDriver) ControlNodeApp(site *store.Site, action string) error {
	if action != "start" && action != "stop" && action != "restart" {
		return errors.New("invalid Node.js action")
	}
	return nil
}

func (m *MockDriver) RunNodeCommand(site *store.Site, action string) (string, error) {
	return fmt.Sprintf("[Mock] npm %s completed successfully in %s (0 vulnerabilities)", action, site.RootDir), nil
}

func (m *MockDriver) GetNodeLogs(site *store.Site, lines int) (string, error) {
	port := 3000
	if site.Node != nil && site.Node.Port > 0 {
		port = site.Node.Port
	}
	return fmt.Sprintf("%s %s [VeloPanel Node.js] Listening on http://127.0.0.1:%d\n%s %s GET / 200 4ms\n",
		time.Now().Add(-2*time.Minute).Format(time.RFC3339), NodeServiceName(site.Domain), port,
		time.Now().Add(-15*time.Second).Format(time.RFC3339), NodeServiceName(site.Domain)), nil
}

// --- Mock Cache (Redis & Memcached) ---
func (m *MockDriver) GetCacheStatus() (*CacheStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return &CacheStatus{
		Redis: RedisStatus{
			Installed:        true,
			Active:           !m.stopped["redis-server"],
			Version:          "7.0.15",
			Host:             "127.0.0.1",
			Port:             6379,
			MaxMemoryMB:      256,
			UsedMemoryMB:     12.4,
			ConnectedClients: 4,
			TotalKeys:        128,
			HitRatePercent:   96.4,
			UptimeSeconds:    86400,
			PHPExtensions:    []string{"PHP 8.3", "PHP 8.4", "PHP 8.5", "PHP 8.6"},
		},
		Memcached: MemcachedStatus{
			Installed:      true,
			Active:         !m.stopped["memcached"],
			Version:        "1.6.24",
			Host:           "127.0.0.1",
			Port:           11211,
			MaxMemoryMB:    256,
			UsedMemoryMB:   8.2,
			CurrItems:      64,
			Connections:    3,
			HitRatePercent: 92.1,
			UptimeSeconds:  86400,
			PHPExtensions:  []string{"PHP 8.3", "PHP 8.4", "PHP 8.5", "PHP 8.6"},
		},
	}, nil
}

func (m *MockDriver) InstallCacheService(service string) error { return nil }
func (m *MockDriver) ControlCacheService(service, action string) error {
	if service == "redis" {
		service = "redis-server"
	} else if service != "memcached" {
		return fmt.Errorf("unknown cache service")
	}
	if action == "flush" {
		return nil
	}
	return m.controlUnits(action, service)
}
func (m *MockDriver) UpdateCacheConfig(service string, maxMemoryMB int, password string) error {
	return nil
}

// --- Mock PostgreSQL ---
func (m *MockDriver) GetPostgresStatus() (*PostgresStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return &PostgresStatus{
		Installed:     true,
		Active:        !m.stopped["postgresql"],
		Version:       "16.4",
		Host:          "127.0.0.1",
		Port:          5432,
		PHPExtensions: []string{"PHP 8.3", "PHP 8.4", "PHP 8.5", "PHP 8.6"},
	}, nil
}

func (m *MockDriver) InstallPostgres() error { return nil }
func (m *MockDriver) ControlPostgres(action string) error {
	return m.controlUnits(action, "postgresql")
}
func (m *MockDriver) GetPostgresStats() (map[string]DatabaseInfo, error) {
	return map[string]DatabaseInfo{}, nil
}
func (m *MockDriver) CreatePostgresDatabase(dbName, username, password string) error {
	if err := ValidateDBIdent(dbName); err != nil {
		return err
	}
	return ValidateDBIdent(username)
}
func (m *MockDriver) ChangePostgresPassword(username, password string) error {
	return ValidateDBIdent(username)
}
func (m *MockDriver) ExportPostgresSQL(dbName string) ([]byte, error) {
	return []byte("-- VeloPanel Demo PostgreSQL Dump for " + dbName + "\n"), nil
}
func (m *MockDriver) DeletePostgresDatabase(dbName, username string) error { return nil }

// --- Mock Email Server ---
func (m *MockDriver) GetMailStatus() (*MailStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return &MailStatus{
		Installed:         true,
		PostfixInstalled:  true,
		PostfixActive:     !m.stopped["postfix"],
		PostfixVersion:    "3.8.6",
		DovecotInstalled:  true,
		DovecotActive:     !m.stopped["dovecot"],
		DovecotVersion:    "2.3.21",
		OpenDKIMInstalled: true,
		OpenDKIMActive:    !m.stopped["opendkim"],
		Fail2banMailJails: true,
		MailHostname:      "mail.velodemo.io",
		ServerIP:          "127.0.0.1",
		QueueCount:        0,
		TLSEnabled:        true,
	}, nil
}

func (m *MockDriver) InstallMailServer(mailHostname string) error { return nil }
func (m *MockDriver) ControlMailServer(action string) error {
	if action == "flush_queue" {
		return nil
	}
	return m.controlUnits(action, "postfix", "dovecot", "opendkim")
}
func (m *MockDriver) HashDovecotPassword(plain string) (string, error) {
	return "{SHA512-CRYPT}$6$demo$" + plain, nil
}
func (m *MockDriver) SyncMailConfig(accounts []store.MailAccount, aliases []store.MailAlias) error {
	return nil
}
func (m *MockDriver) GetDomainDKIM(domain string) (string, error) {
	return "v=DKIM1; h=sha256; k=rsa; p=MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA_DEMO_KEY", nil
}

func (m *MockDriver) GetWebmailStatus() (*WebAppStatus, error) {
	return &WebAppStatus{Name: "SnappyMail Webmail", Installed: true, Version: "2.38.2", Port: WebmailPort, InstallDir: WebmailInstallDir}, nil
}
func (m *MockDriver) InstallWebmail() error { return nil }
func (m *MockDriver) GetAdminerStatus() (*WebAppStatus, error) {
	return &WebAppStatus{Name: "Adminer (PostgreSQL & MySQL)", Installed: true, Version: "4.8.1", Port: AdminerPort, InstallDir: AdminerInstallDir}, nil
}
func (m *MockDriver) InstallAdminer() error { return nil }
func (m *MockDriver) SyncProtectedDirPassword(siteID, dirID, username, password string) error {
	return nil
}
func (m *MockDriver) RemoveProtectedDirUser(siteID, dirID, username string) error { return nil }
func (m *MockDriver) DeleteProtectedDirFile(siteID, dirID string) error           { return nil }
