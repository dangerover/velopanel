package driver

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"velopanel/internal/store"
)

var (
	domainRegex = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$`)
	dbIdentRe   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{1,31}$`)
	phpVerRe    = regexp.MustCompile(`^(7\.4|8\.[0-6])$`)
	lsSerialRe  = regexp.MustCompile(`^(TRIAL|[A-Za-z0-9\-]{8,64})$`)
	cronFieldRe = regexp.MustCompile(`^[0-9\*\/,\-]+$`)
	ftpUserRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._@\-]{1,47}$`)
)

func ValidateFTPUsername(u string) error {
	if !ftpUserRe.MatchString(u) {
		return fmt.Errorf("gecersiz FTP kullanici adi (2-48 karakter, a-z 0-9 . _ - @): %q", u)
	}
	return nil
}

func ValidateCronSchedule(expr string) error {
	expr = strings.TrimSpace(expr)
	switch expr {
	case "@reboot", "@yearly", "@annually", "@monthly", "@weekly", "@daily", "@midnight", "@hourly":
		return nil
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return errors.New("gecersiz cron zamanlamasi (5 alan gerekli, orn: */5 * * * * veya @daily)")
	}
	for _, f := range fields {
		if !cronFieldRe.MatchString(f) {
			return fmt.Errorf("gecersiz cron alani: %q", f)
		}
	}
	return nil
}

func ValidateCronUser(u string) error {
	if u != "www-data" && u != "root" {
		return errors.New("cron kullanicisi yalnizca 'www-data' veya 'root' olabilir")
	}
	return nil
}

func ValidateCronCommand(cmd string) error {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return errors.New("cron komutu bos olamaz")
	}
	if strings.ContainsAny(cmd, "\r\n") {
		return errors.New("cron komutu tek satir olmalidir")
	}
	return nil
}

func ValidateLiteSpeedSerial(s string) error {
	s = strings.TrimSpace(s)
	if !lsSerialRe.MatchString(s) {
		return errors.New("gecersiz LiteSpeed seri anahtari (TRIAL veya gecerli Enterprise lisans anahtari girin)")
	}
	return nil
}

func MaskSerial(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.EqualFold(s, "TRIAL") {
		return "TRIAL (15 Gunluk Enterprise Deneme)"
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "-****-****-" + s[len(s)-4:]
}

func ValidateDomain(d string) error {
	d = strings.ToLower(strings.TrimSpace(d))
	if len(d) < 3 || len(d) > 253 || !domainRegex.MatchString(d) {
		return fmt.Errorf("gecersiz domain adi: %q", d)
	}
	return nil
}

func ValidateDBIdent(s string) error {
	if !dbIdentRe.MatchString(s) {
		return fmt.Errorf("gecersiz veritabani/kullanici adi (harf ile baslamali, 2-32 karakter, sadece a-z 0-9 _): %q", s)
	}
	return nil
}

func ValidatePHPVersion(v string) error {
	if v == "none" || v == "" {
		return nil
	}
	if !phpVerRe.MatchString(v) {
		return fmt.Errorf("desteklenmeyen PHP surumu: %q", v)
	}
	return nil
}

type SystemMetrics struct {
	Hostname       string        `json:"hostname"`
	OS             string        `json:"os"`
	Kernel         string        `json:"kernel"`
	Arch           string        `json:"arch,omitempty"`
	Virtualization string        `json:"virtualization,omitempty"`
	Timezone       string        `json:"timezone,omitempty"`
	IPAddress      string        `json:"ip_address"`
	IPv6Address    string        `json:"ipv6_address,omitempty"`
	UptimeSeconds  int64         `json:"uptime_seconds"`
	CPUModel       string        `json:"cpu_model,omitempty"`
	CPUCores       int           `json:"cpu_cores"`
	CPUMHz         float64       `json:"cpu_mhz,omitempty"`
	CPUCache       string        `json:"cpu_cache,omitempty"`
	CPUPercent     float64       `json:"cpu_percent"`
	Load1          float64       `json:"load_1"`
	Load5          float64       `json:"load_5"`
	Load15         float64       `json:"load_15"`
	MemTotalMB     uint64        `json:"mem_total_mb"`
	MemUsedMB      uint64        `json:"mem_used_mb"`
	MemAvailMB     uint64        `json:"mem_avail_mb"`
	MemCachedMB    uint64        `json:"mem_cached_mb"`
	MemPercent     float64       `json:"mem_percent"`
	SwapTotalMB    uint64        `json:"swap_total_mb"`
	SwapUsedMB     uint64        `json:"swap_used_mb"`
	SwapPercent    float64       `json:"swap_percent"`
	DiskTotalGB    float64       `json:"disk_total_gb"`
	DiskUsedGB     float64       `json:"disk_used_gb"`
	DiskFreeGB     float64       `json:"disk_free_gb"`
	DiskPercent    float64       `json:"disk_percent"`
	DiskFS         string        `json:"disk_fs,omitempty"`
	Mode           string        `json:"mode"`
	WebEngine      string        `json:"web_engine"`
	Services       []ServiceInfo `json:"services"`
}

type OpenLiteSpeedStatus struct {
	Installed      bool     `json:"installed"`
	Active         bool     `json:"active"`
	WebEngine      string   `json:"web_engine"`
	Version        string   `json:"version"`
	WebAdminPort   int      `json:"webadmin_port"`
	QUICEnabled    bool     `json:"quic_enabled"`
	LSPHPVersions  []string `json:"lsphp_versions"`
	InstallRunning bool     `json:"install_running"`
	InstallLog     string   `json:"install_log"`
}

type LiteSpeedStatus struct {
	NginxStatus string `json:"nginx_status"`
	Installed      bool     `json:"installed"`
	Active         bool     `json:"active"`
	WebEngine      string   `json:"web_engine"` // "nginx" or "litespeed"
	Version        string   `json:"version"`
	Edition        string   `json:"edition"` // "Enterprise" or ""
	LicenseStatus  string   `json:"license_status"`
	LicenseType    string   `json:"license_type"` // "enterprise", "trial", "missing"
	SerialMasked   string   `json:"serial_masked"`
	WebAdminPort   int      `json:"webadmin_port"`
	QUICEnabled    bool     `json:"quic_enabled"`
	LSPHPVersions  []string `json:"lsphp_versions"`
	InstallRunning bool     `json:"install_running"`
	InstallLog     string   `json:"install_log"`
}

type ServiceInfo struct {
	Unselected bool `json:"unselected,omitempty"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Active bool   `json:"active"`
	Status string `json:"status"`
	Memory string `json:"memory,omitempty"`
}

type PHPVersionInfo struct {
	Version      string   `json:"version"`
	FullVersion  string   `json:"full_version,omitempty"`
	LSPHPVersion string   `json:"lsphp_version,omitempty"`
	Installed    bool     `json:"installed"`
	Active       bool     `json:"active"`
	SocketPath   string   `json:"socket_path"`
	IniPath      string   `json:"ini_path"`
	Extensions   []string `json:"extensions"`
	Settings     PHPIni   `json:"settings"`
}

type PHPInstallStatus struct {
	Running bool   `json:"running"`
	Version string `json:"version,omitempty"`
	Log     string `json:"log,omitempty"`
}

type PHPIni struct {
	MemoryLimit       string `json:"memory_limit"`
	UploadMaxFilesize string `json:"upload_max_filesize"`
	PostMaxSize       string `json:"post_max_size"`
	MaxExecutionTime  string `json:"max_execution_time"`
	MaxInputVars      string `json:"max_input_vars"`
	DisplayErrors     string `json:"display_errors"`
}

type SSLResult struct {
	Enabled   bool   `json:"enabled"`
	Issuer    string `json:"issuer"`
	ExpiresAt string `json:"expires_at"`
	Message   string `json:"message"`
}

type FileEntry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"is_dir"`
	Size    int64     `json:"size"`
	Mode    string    `json:"mode"`
	ModTime time.Time `json:"mod_time"`
}

type DatabaseInfo struct {
	Name   string  `json:"name"`
	SizeMB float64 `json:"size_mb"`
	Tables int     `json:"tables"`
}

type Driver interface {
	Mode() string
	GetMetrics() (*SystemMetrics, error)
	RestartService(name string) error

	// Sites & Nginx
	ProvisionSite(site *store.Site) error
	UpdateSiteConfig(site *store.Site) error
	DeleteSite(site *store.Site, deleteFiles bool) error
	GetNginxConfig(domain string) (string, error)
	SaveNginxConfig(domain, content string) error
	GetSiteLogs(domain, kind string, lines int) (string, error)
	ClearSiteLogs(domain, kind string) error
	InstallWordPress(site *store.Site) error
	FixSitePermissions(site *store.Site) error

	// SSL
	IssueSSL(site *store.Site, email string) (*SSLResult, error)
	RenewSSL(domain string) (*SSLResult, error)
	RemoveSSL(site *store.Site) error
	CheckSSLInfo(domain string) (*SSLResult, error)

	// Multi-PHP
	ListPHPVersions() ([]PHPVersionInfo, error)
	InstallPHPVersion(version string) error
	GetPHPInstallStatus() (*PHPInstallStatus, error)
	UpdatePHPIni(version string, ini PHPIni) error
	RestartPHPFPM(version string) error

	// Databases
	CreateDatabase(dbName, username, password string) error
	ChangeDatabasePassword(dbName, username, password string) error
	ExportDatabaseSQL(dbName string) ([]byte, error)
	DeleteDatabase(dbName, username string) error
	GetDatabaseStats() (map[string]DatabaseInfo, error)

	// Web Server Engine & LiteSpeed Enterprise
	SetActiveEngine(engine string)
	GetActiveEngine() string
	GetLiteSpeedStatus() (*LiteSpeedStatus, error)
	InstallLiteSpeed(serial, adminPass string, installLSPHP bool) error
	ApplyLiteSpeedLicense(serial string) (string, error)
	VerifyLiteSpeedLicense() (string, error)
	MigrateLiteSpeedLicense() (string, error)
	ControlLiteSpeed(action string) error
	SwitchWebEngine(engine string, sites []store.Site) error
	GetLiteSpeedVHostConfig(domain string) (string, error)
	SaveLiteSpeedVHostConfig(domain, content string) error
	GetOpenLiteSpeedStatus() (*OpenLiteSpeedStatus, error)
	InstallOpenLiteSpeed(adminPass string, installLSPHP bool) error
	ControlOpenLiteSpeed(action string) error
	SyncOpenLiteSpeedSites(sites []store.Site, reload bool) error
	GetOLSVHostConfig(domain string) (string, error)
	SaveOLSVHostConfig(domain, content string) error

	// Cron Jobs
	SyncCronJobs(jobs []store.CronJob) error
	RunCronJobNow(job store.CronJob) (string, error)
	GetCronJobLog(jobID string, lines int) (string, error)

	// System & Stack Updates (Linux OS, Kernel, PHP, MariaDB, phpMyAdmin, LiteSpeed, Nginx)
	GetUpdatesStatus() (*UpdatesReport, error)
	CheckUpdates() (*UpdatesReport, error)
	ApplyUpdate(target string) error
	RebootSystem() error
	ShutdownSystem() error
	VerifySystemRootPassword(password string) bool
	ChangeSystemRootPassword(newPassword string) error

	// AutoSSL System Integration
	EnsureAutoSSLSystemHook() error
	RenewAllSSL() (string, error)
	GetServerPublicIP() string

	// Live Resource & Network Monitor
	GetLiveMonitor() (*LiveMonitorReport, error)

	// FTP Server (Pure-FTPd Virtual Users)
	GetFTPStatus() (*FTPStatus, error)
	CreateFTPAccount(username, password, directory, owner string) error
	ChangeFTPPassword(username, password string) error
	DeleteFTPAccount(username string) error

	// DNS Server (BIND9 Authoritative Zones)
	GetDNSStatus() (*DNSStatus, error)
	InstallDNSServer() error
	ControlDNSServer(action string) error
	SyncDNSZones(zones []store.DNSZone) error
	LookupDNS(domain, recordType, server string) (string, error)

	// Security Center (UFW Firewall, Fail2ban, SSH & Hardening)
	GetSecurityStatus() (*SecurityReport, error)
	AddFirewallRule(port, proto, action, fromIP string) error
	DeleteFirewallRule(index int) error
	BanIP(ip, jail string) error
	UnbanIP(ip, jail string) error
	ApplySecurityHardening() (string, error)

	// Backup & Restore Manager
	CreateSiteBackup(site store.Site, dbNames []string, includeFiles, includeDB bool) (*BackupArchiveResult, error)
	CreateFullBackup(sites []store.Site, dbs []store.Database, dataDir string) (*BackupArchiveResult, error)
	RestoreSiteBackup(filePath string, site store.Site, restoreFiles, restoreDB bool) (string, error)
	RestoreFullBackup(filePath string, sites []store.Site, restoreFiles, restoreDB bool) (string, error)
	RestoreUploadedFile(filePath, origFilename string, site store.Site, dbName string, restoreFiles, restoreDB bool) (string, error)
	DeleteBackupFile(filePath string) error
	GetBackupStorageStats() (*BackupStorageStats, error)
	TestRemoteSSHBackup(cfg store.RemoteSSHBackupConfig) (*RemoteSSHTestResult, error)
	UploadAndPruneRemoteSSHBackup(cfg store.RemoteSSHBackupConfig, localFilePath, targetPrefix string) (*RemoteSSHUploadResult, error)
	ListRemoteSSHBackups(cfg store.RemoteSSHBackupConfig) ([]RemoteSSHBackupFile, error)
	DownloadRemoteSSHBackup(cfg store.RemoteSSHBackupConfig, filename string) (string, int64, error)

	// Server Hostname Domain & Panel SSL
	EnsureDefaultVHost(sites []store.Site) error
	SetHostnameConfig(cfg store.HostnameConfig)
	GetHostnameStatus(cfg store.HostnameConfig) (*HostnameStatus, error)
	ConfigureHostname(cfg store.HostnameConfig, sites []store.Site) error
	IssueHostnameSSL(cfg *store.HostnameConfig, sites []store.Site, email string) (*SSLResult, error)
	RenewHostnameSSL(cfg *store.HostnameConfig) (*SSLResult, error)
	RemoveHostnameSSL(cfg *store.HostnameConfig, sites []store.Site) error

	// Node.js Application Manager (systemd + npm + journalctl)
	GetNodeStatus(site *store.Site) (*NodeAppStatus, error)
	SyncNodeService(site *store.Site, startNow bool) error
	RemoveNodeService(site *store.Site) error
	ControlNodeApp(site *store.Site, action string) error
	RunNodeCommand(site *store.Site, action string) (string, error)
	GetNodeLogs(site *store.Site, lines int) (string, error)

	// Cache Services (Redis & Memcached)
	GetCacheStatus() (*CacheStatus, error)
	InstallCacheService(service string) error
	ControlCacheService(service, action string) error
	UpdateCacheConfig(service string, maxMemoryMB int, password string) error

	// PostgreSQL Database Server
	GetPostgresStatus() (*PostgresStatus, error)
	InstallPostgres() error
	ControlPostgres(action string) error
	GetPostgresStats() (map[string]DatabaseInfo, error)
	CreatePostgresDatabase(dbName, username, password string) error
	ChangePostgresPassword(username, password string) error
	ExportPostgresSQL(dbName string) ([]byte, error)
	DeletePostgresDatabase(dbName, username string) error

	// Email Server (Postfix + Dovecot + OpenDKIM)
	GetMailStatus() (*MailStatus, error)
	InstallMailServer(mailHostname string) error
	ControlMailServer(action string) error
	HashDovecotPassword(plain string) (string, error)
	SyncMailConfig(accounts []store.MailAccount, aliases []store.MailAlias) error
	GetDomainDKIM(domain string) (string, error)

	// Built-in Web Apps (Webmail SnappyMail :8082 & Adminer PostgreSQL/MySQL :8083)
	GetWebmailStatus() (*WebAppStatus, error)
	InstallWebmail() error
	GetAdminerStatus() (*WebAppStatus, error)
	InstallAdminer() error

	// Directory Privacy (.htpasswd management)
	SyncProtectedDirPassword(siteID, dirID, username, password string) error
	RemoveProtectedDirUser(siteID, dirID, username string) error
	DeleteProtectedDirFile(siteID, dirID string) error
}

type WebAppStatus struct {
	Name           string `json:"name"`
	Installed      bool   `json:"installed"`
	Version        string `json:"version,omitempty"`
	Port           int    `json:"port"`
	InstallDir     string `json:"install_dir"`
	InstallRunning bool   `json:"install_running"`
	InstallLog     string `json:"install_log,omitempty"`
}

type RedisStatus struct {
	Installed        bool     `json:"installed"`
	Active           bool     `json:"active"`
	Version          string   `json:"version"`
	Host             string   `json:"host"`
	Port             int      `json:"port"`
	MaxMemoryMB      int      `json:"max_memory_mb"`
	UsedMemoryMB     float64  `json:"used_memory_mb"`
	ConnectedClients int      `json:"connected_clients"`
	TotalKeys        int64    `json:"total_keys"`
	HitRatePercent   float64  `json:"hit_rate_percent"`
	UptimeSeconds    int64    `json:"uptime_seconds"`
	PasswordSet      bool     `json:"password_set"`
	PHPExtensions    []string `json:"php_extensions"`
}

type MemcachedStatus struct {
	Installed      bool     `json:"installed"`
	Active         bool     `json:"active"`
	Version        string   `json:"version"`
	Host           string   `json:"host"`
	Port           int      `json:"port"`
	MaxMemoryMB    int      `json:"max_memory_mb"`
	UsedMemoryMB   float64  `json:"used_memory_mb"`
	CurrItems      int64    `json:"curr_items"`
	Connections    int      `json:"connections"`
	HitRatePercent float64  `json:"hit_rate_percent"`
	UptimeSeconds  int64    `json:"uptime_seconds"`
	PHPExtensions  []string `json:"php_extensions"`
}

type CacheStatus struct {
	Redis          RedisStatus     `json:"redis"`
	Memcached      MemcachedStatus `json:"memcached"`
	InstallRunning bool            `json:"install_running"`
	InstallService string          `json:"install_service,omitempty"`
	InstallLog     string          `json:"install_log,omitempty"`
}

type PostgresStatus struct {
	Installed      bool     `json:"installed"`
	Active         bool     `json:"active"`
	Version        string   `json:"version"`
	Host           string   `json:"host"`
	Port           int      `json:"port"`
	PHPExtensions  []string `json:"php_extensions"`
	InstallRunning bool     `json:"install_running"`
	InstallLog     string   `json:"install_log,omitempty"`
}

type MailStatus struct {
	Installed         bool   `json:"installed"`
	PostfixInstalled  bool   `json:"postfix_installed"`
	PostfixActive     bool   `json:"postfix_active"`
	PostfixVersion    string `json:"postfix_version"`
	DovecotInstalled  bool   `json:"dovecot_installed"`
	DovecotActive     bool   `json:"dovecot_active"`
	DovecotVersion    string `json:"dovecot_version"`
	OpenDKIMInstalled bool   `json:"opendkim_installed"`
	OpenDKIMActive    bool   `json:"opendkim_active"`
	Fail2banMailJails bool   `json:"fail2ban_mail_jails"`
	MailHostname      string `json:"mail_hostname"`
	ServerIP          string `json:"server_ip"`
	QueueCount        int    `json:"queue_count"`
	TLSEnabled        bool   `json:"tls_enabled"`
	InstallRunning    bool   `json:"install_running"`
	InstallLog        string `json:"install_log,omitempty"`
}

type NodeRuntimeInfo struct {
	Installed   bool   `json:"installed"`
	NodeVersion string `json:"node_version"`
	NPMVersion  string `json:"npm_version"`
	NodePath    string `json:"node_path"`
	NPMPath     string `json:"npm_path"`
}

type NodeAppStatus struct {
	Runtime     NodeRuntimeInfo `json:"runtime"`
	ServiceName string          `json:"service_name"`
	Active      bool            `json:"active"`
	State       string          `json:"state"` // active, inactive, failed, not-configured
	Enabled     bool            `json:"enabled"`
	PID         int             `json:"pid"`
	MemoryMB    float64         `json:"memory_mb"`
	Uptime      string          `json:"uptime,omitempty"`
	Port        int             `json:"port"`
	PortOpen    bool            `json:"port_open"`
	AppDir      string          `json:"app_dir"`
	HasPkgJSON  bool            `json:"has_package_json"`
	Scripts     []string        `json:"scripts,omitempty"`
}

type HostnameStatus struct {
	SystemHostname      string   `json:"system_hostname"`
	ServerIP            string   `json:"server_ip"`
	Domain              string   `json:"domain"`
	DNSResolvedIPs      []string `json:"dns_resolved_ips"`
	DNSReady            bool     `json:"dns_ready"`
	SSLEnabled          bool     `json:"ssl_enabled"`
	ForceHTTPS          bool     `json:"force_https"`
	SSLIssuer           string   `json:"ssl_issuer,omitempty"`
	SSLExpiresAt        string   `json:"ssl_expires_at,omitempty"`
	Email               string   `json:"email,omitempty"`
	SyncPureFTPd        bool     `json:"sync_pureftpd"`
	ActiveEngine        string   `json:"active_engine"`
	PanelHTTPSURL       string   `json:"panel_https_url,omitempty"`
	PanelDirectHTTPSURL string   `json:"panel_direct_https_url,omitempty"`
	PanelHTTPURL        string   `json:"panel_http_url,omitempty"`
	UpdatedAt           string   `json:"updated_at,omitempty"`
}

type BackupArchiveResult struct {
	Filename       string   `json:"filename"`
	FilePath       string   `json:"file_path"`
	SizeBytes      int64    `json:"size_bytes"`
	DatabaseNames  []string `json:"database_names"`
	IncludesConfig bool     `json:"includes_config"`
}

type BackupStorageStats struct {
	Dir       string `json:"dir"`
	UsedBytes int64  `json:"used_bytes"`
	FreeBytes int64  `json:"free_bytes"`
	FileCount int    `json:"file_count"`
}

type RemoteSSHTestResult struct {
	OK            bool   `json:"ok"`
	Hostname      string `json:"hostname"`
	RemoteDir     string `json:"remote_dir"`
	DiskFree      string `json:"disk_free"`
	ExistingFiles int    `json:"existing_files"`
	Message       string `json:"message"`
}

type RemoteSSHUploadResult struct {
	RemotePath  string   `json:"remote_path"`
	SizeBytes   int64    `json:"size_bytes"`
	PrunedFiles []string `json:"pruned_files"`
	Message     string   `json:"message"`
}

type RemoteSSHBackupFile struct {
	Filename   string `json:"filename"`
	SizeBytes  int64  `json:"size_bytes"`
	ModifiedAt string `json:"modified_at"`
}

type DNSStatus struct {
	Installed      bool   `json:"installed"`
	Active         bool   `json:"active"`
	Version        string `json:"version"`
	ServerIP       string `json:"server_ip"`
	Port53Open     bool   `json:"port53_open"`
	InstallRunning bool   `json:"install_running"`
	InstallLog     string `json:"install_log,omitempty"`
}

type FirewallRule struct {
	Index  int    `json:"index"`
	To     string `json:"to"`
	Action string `json:"action"`
	From   string `json:"from"`
}

type Fail2banJail struct {
	Name            string   `json:"name"`
	CurrentlyFailed int      `json:"currently_failed"`
	CurrentlyBanned int      `json:"currently_banned"`
	TotalBanned     int      `json:"total_banned"`
	BannedIPs       []string `json:"banned_ips"`
}

type SecurityCheck struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // ok, warn, fail
	Detail string `json:"detail"`
}

type SecurityReport struct {
	Score               int             `json:"score"`
	UFWInstalled        bool            `json:"ufw_installed"`
	UFWActive           bool            `json:"ufw_active"`
	FirewallRules       []FirewallRule  `json:"firewall_rules"`
	Fail2banInstalled   bool            `json:"fail2ban_installed"`
	Fail2banActive      bool            `json:"fail2ban_active"`
	Jails               []Fail2banJail  `json:"jails"`
	SSHPort             string          `json:"ssh_port"`
	SSHPasswordAuth     string          `json:"ssh_password_auth"`
	SSHPermitRoot       string          `json:"ssh_permit_root"`
	UnattendedUpgrades  bool            `json:"unattended_upgrades"`
	SysctlHardened      bool            `json:"sysctl_hardened"`
	InitialCredsPresent bool            `json:"initial_creds_present"`
	Checks              []SecurityCheck `json:"checks"`
	HardeningRunning    bool            `json:"hardening_running"`
	HardeningLog        string          `json:"hardening_log,omitempty"`
}

type FTPStatus struct {
	Installed    bool   `json:"installed"`
	Active       bool   `json:"active"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	PassiveRange string `json:"passive_range"`
	TLSEnabled   bool   `json:"tls_enabled"`
}

type NetInterfaceStat struct {
	Name       string  `json:"name"`
	RxBytesSec float64 `json:"rx_bytes_sec"`
	TxBytesSec float64 `json:"tx_bytes_sec"`
	RxTotal    uint64  `json:"rx_total"`
	TxTotal    uint64  `json:"tx_total"`
}

type TrafficPoint struct {
	Time       string  `json:"time"`
	RxBytesSec float64 `json:"rx_bytes_sec"`
	TxBytesSec float64 `json:"tx_bytes_sec"`
	CPUPercent float64 `json:"cpu_percent"`
	MemPercent float64 `json:"mem_percent"`
}

type SoftwareUsage struct {
	Name       string  `json:"name"`
	Key        string  `json:"key"`
	Category   string  `json:"category"` // web, php, db, panel, system
	User       string  `json:"user"`
	Instances  int     `json:"instances"`
	CPUPercent float64 `json:"cpu_percent"`
	MemMB      float64 `json:"mem_mb"`
	MemPercent float64 `json:"mem_percent"`
}

type ProcessUsage struct {
	PID        int     `json:"pid"`
	User       string  `json:"user"`
	Name       string  `json:"name"`
	Command    string  `json:"command"`
	CPUPercent float64 `json:"cpu_percent"`
	MemMB      float64 `json:"mem_mb"`
	MemPercent float64 `json:"mem_percent"`
}

type LiveMonitorReport struct {
	Timestamp    string             `json:"timestamp"`
	CPUPercent   float64            `json:"cpu_percent"`
	MemUsedMB    uint64             `json:"mem_used_mb"`
	MemTotalMB   uint64             `json:"mem_total_mb"`
	MemPercent   float64            `json:"mem_percent"`
	RxBytesSec   float64            `json:"rx_bytes_sec"`
	TxBytesSec   float64            `json:"tx_bytes_sec"`
	RxTotalBytes uint64             `json:"rx_total_bytes"`
	TxTotalBytes uint64             `json:"tx_total_bytes"`
	Interfaces   []NetInterfaceStat `json:"interfaces"`
	History      []TrafficPoint     `json:"history"`
	Software     []SoftwareUsage    `json:"software"`
	TopProcesses []ProcessUsage     `json:"top_processes"`
}

type ComponentUpdate struct {
	ID              string   `json:"id"` // linux, kernel, php, mariadb, phpmyadmin, litespeed, nginx
	Name            string   `json:"name"`
	Installed       bool     `json:"installed"`
	CurrentVersion  string   `json:"current_version"`
	LatestVersion   string   `json:"latest_version"`
	UpdateAvailable bool     `json:"update_available"`
	Packages        []string `json:"packages,omitempty"`
	Detail          string   `json:"detail,omitempty"`
}

type UpdatesReport struct {
	CheckedAt      string            `json:"checked_at"`
	OSPrettyName   string            `json:"os_pretty_name,omitempty"`
	RunningKernel  string            `json:"running_kernel,omitempty"`
	RebootRequired bool              `json:"reboot_required"`
	RebootPackages []string          `json:"reboot_packages,omitempty"`
	TotalAvailable int               `json:"total_available"`
	Updating       bool              `json:"updating"`
	UpdatingTarget string            `json:"updating_target,omitempty"`
	UpdateLog      string            `json:"update_log,omitempty"`
	Components     []ComponentUpdate `json:"components"`
}

// ResolveSafePath resolves a relative user path inside baseDir and guarantees no path traversal.
func ResolveSafePath(baseDir, rel string) (string, error) {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	cleaned := filepath.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	target := filepath.Join(absBase, cleaned)
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if absTarget != absBase && !strings.HasPrefix(absTarget, absBase+string(os.PathSeparator)) {
		return "", errors.New("guvenlik hatasi: dizin disina erisim engellendi")
	}
	return absTarget, nil
}

// SafeUnzip extracts a zip archive safely inside destDir, preventing Zip Slip.
func SafeUnzip(zipPath, destDir string) (int, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, err
	}
	defer r.Close()

	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, f := range r.File {
		targetPath := filepath.Join(absDest, f.Name)
		absTarget, err := filepath.Abs(targetPath)
		if err != nil {
			return count, err
		}
		if absTarget != absDest && !strings.HasPrefix(absTarget, absDest+string(os.PathSeparator)) {
			return count, fmt.Errorf("gecersiz zip yolu: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(absTarget, 0755); err != nil {
				return count, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(absTarget), 0755); err != nil {
			return count, err
		}
		rc, err := f.Open()
		if err != nil {
			return count, err
		}
		outFile, err := os.OpenFile(absTarget, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode()&0644|0644)
		if err != nil {
			rc.Close()
			return count, err
		}
		// Limit single file extraction to 512MB for safety
		_, copyErr := io.Copy(outFile, io.LimitReader(rc, 512*1024*1024))
		outFile.Close()
		rc.Close()
		if copyErr != nil {
			return count, copyErr
		}
		count++
	}
	return count, nil
}
