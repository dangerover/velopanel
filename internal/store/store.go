package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type NodeConfig struct {
	Enabled      bool   `json:"enabled"`
	Port         int    `json:"port"`          // Local loopback port (3000..65000)
	StartCommand string `json:"start_command"` // e.g. "node server.js", "npm start"
	AppDir       string `json:"app_dir"`       // Relative subdir inside RootDir ("" = RootDir)
	EnvVars      string `json:"env_vars"`      // Multiline KEY=VALUE pairs
	AutoStart    bool   `json:"auto_start"`    // Enable systemd service on boot
}

type SiteRedirect struct {
	ID           string    `json:"id"`
	SourcePath   string    `json:"source_path"`
	TargetURL    string    `json:"target_url"`
	StatusCode   int       `json:"status_code"` // 301 or 302
	PreservePath bool      `json:"preserve_path"`
	CreatedAt    time.Time `json:"created_at"`
}

type ProtectedDir struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Label     string    `json:"label"`
	Users     []string  `json:"users"`
	CreatedAt time.Time `json:"created_at"`
}

type Site struct {
	BillingManaged bool           `json:"billing_managed,omitempty"`
	Isolated       bool           `json:"isolated,omitempty"`
	ID             string         `json:"id"`
	Domain         string         `json:"domain"`
	Aliases        []string       `json:"aliases"`
	RootDir        string         `json:"root_dir"`
	PublicSubdir   string         `json:"public_subdir"`
	PHPVersion     string         `json:"php_version"`
	Preset         string         `json:"preset"` // php, wordpress, laravel, mvc, static, nodejs
	SSLEnabled     bool           `json:"ssl_enabled"`
	ForceHTTPS     bool           `json:"force_https"`
	SSLExpiresAt   string         `json:"ssl_expires_at,omitempty"`
	SSLIssuer      string         `json:"ssl_issuer,omitempty"`
	LSCacheEnabled bool           `json:"lscache_enabled"`
	Node           *NodeConfig    `json:"node,omitempty"`
	Redirects      []SiteRedirect `json:"redirects,omitempty"`
	ProtectedDirs  []ProtectedDir `json:"protected_dirs,omitempty"`
	Status         string         `json:"status"` // active, suspended
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type Database struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	SiteID    string    `json:"site_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type PostgresDB struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	SiteID    string    `json:"site_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type MailAccount struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Domain       string    `json:"domain"`
	LocalPart    string    `json:"local_part"`
	PasswordHash string    `json:"password_hash,omitempty"`
	QuotaMB      int       `json:"quota_mb"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
}

type MailAlias struct {
	ID          string    `json:"id"`
	Source      string    `json:"source"` // e.g. info@example.com
	Domain      string    `json:"domain"`
	Destination string    `json:"destination"` // e.g. admin@gmail.com
	CreatedAt   time.Time `json:"created_at"`
}

type FTPAccount struct {
	ID         string    `json:"id"`
	Username   string    `json:"username"`
	SiteID     string    `json:"site_id"`
	SiteDomain string    `json:"site_domain"`
	Directory  string    `json:"directory"`
	CreatedAt  time.Time `json:"created_at"`
}

type SitePermissions struct {
	Node      *bool `json:"node,omitempty"`
	Mail      *bool `json:"mail,omitempty"`
	PHP       bool  `json:"php"`
	SSL       bool  `json:"ssl"`
	Files     bool  `json:"files"`
	Databases bool  `json:"databases"`
	FTP       bool  `json:"ftp"`
	Crons     bool  `json:"crons"`
	Logs      bool  `json:"logs"`
	VHost     bool  `json:"vhost"`
	DNS       bool  `json:"dns"`
	Backups   bool  `json:"backups"`
}

func DefaultSitePermissions() SitePermissions {
	return SitePermissions{
		PHP:       true,
		SSL:       true,
		Files:     true,
		Databases: true,
		FTP:       true,
		Crons:     true,
		Logs:      true,
		VHost:     false,
		DNS:       true,
		Backups:   true,
	}
}

type PanelUser struct {
	ClientOf     string          `json:"client_of,omitempty"`
	ID           string          `json:"id"`
	Username     string          `json:"username"`
	PasswordHash string          `json:"password_hash"`
	SiteID       string          `json:"site_id"`
	SiteDomain   string          `json:"site_domain"`
	Permissions  SitePermissions `json:"permissions"`
	Active       bool            `json:"active"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type Activity struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Status    string    `json:"status"` // ok, error
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

type CronJob struct {
	Isolated   bool      `json:"isolated,omitempty"`
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	SiteID     string    `json:"site_id,omitempty"`     // empty = global/system
	SiteDomain string    `json:"site_domain,omitempty"` // display helper
	User       string    `json:"user"`                  // "www-data" or "root"
	Schedule   string    `json:"schedule"`              // 5-field cron or @daily/@hourly/...
	Command    string    `json:"command"`
	Enabled    bool      `json:"enabled"`
	LastRunAt  string    `json:"last_run_at,omitempty"`
	LastStatus string    `json:"last_status,omitempty"` // ok, error
	LastOutput string    `json:"last_output,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Admin struct {
	Username     string    `json:"username"`
	PasswordHash string    `json:"password_hash"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type AutoSSLSiteResult struct {
	Domain  string `json:"domain"`
	Action  string `json:"action"` // issued, renewed, valid, skipped_dns, error
	Message string `json:"message"`
}

type AutoSSLConfig struct {
	Enabled       bool                `json:"enabled"`
	DailyHour     int                 `json:"daily_hour"`
	DailyMinute   int                 `json:"daily_minute"`
	Email         string              `json:"email"`
	AutoIssueNew  bool                `json:"auto_issue_new"`
	ForceHTTPSNew bool                `json:"force_https_new"`
	LastRunAt     string              `json:"last_run_at,omitempty"`
	LastStatus    string              `json:"last_status,omitempty"` // ok, warning, error
	LastLog       string              `json:"last_log,omitempty"`
	LastResults   []AutoSSLSiteResult `json:"last_results,omitempty"`
}

type DNSRecord struct {
	ID       string `json:"id"`
	Type     string `json:"type"` // A, AAAA, CNAME, MX, TXT, NS, SRV, CAA
	Name     string `json:"name"` // @, www, mail, *, etc.
	Value    string `json:"value"`
	TTL      int    `json:"ttl"`
	Priority int    `json:"priority,omitempty"`
}

type DNSZone struct {
	ID          string      `json:"id"`
	Domain      string      `json:"domain"`
	SiteID      string      `json:"site_id,omitempty"`
	PrimaryNS   string      `json:"primary_ns"`
	SecondaryNS string      `json:"secondary_ns"`
	AdminEmail  string      `json:"admin_email"`
	Serial      uint32      `json:"serial"`
	Records     []DNSRecord `json:"records"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

type BackupRecord struct {
	ID             string    `json:"id"`
	Scope          string    `json:"scope"` // "site" or "full"
	SiteID         string    `json:"site_id,omitempty"`
	SiteDomain     string    `json:"site_domain"`
	Filename       string    `json:"filename"`
	FilePath       string    `json:"file_path"`
	SizeBytes      int64     `json:"size_bytes"`
	IncludesFiles  bool      `json:"includes_files"`
	IncludesDB     bool      `json:"includes_db"`
	IncludesConfig bool      `json:"includes_config"`
	DatabaseNames  []string  `json:"database_names,omitempty"`
	Trigger        string    `json:"trigger"` // "manual" or "scheduled"
	Status         string    `json:"status"`  // "ok" or "error"
	Note           string    `json:"note,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type RemoteSSHBackupConfig struct {
	Enabled         bool   `json:"enabled"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	AuthType        string `json:"auth_type"` // "password" or "key"
	Password        string `json:"password,omitempty"`
	PrivateKey      string `json:"private_key,omitempty"`
	RemoteDir       string `json:"remote_dir"`
	PrunePrevious   bool   `json:"prune_previous"` // Clean previous remote backup(s) after upload succeeds
	RemoteKeep      int    `json:"remote_keep"`    // Number of backups to keep per target on remote (default 1)
	DeleteLocal     bool   `json:"delete_local"`   // Optionally delete local archive after remote upload succeeds
	LastSyncAt      string `json:"last_sync_at,omitempty"`
	LastSyncStatus  string `json:"last_sync_status,omitempty"`
	LastSyncMessage string `json:"last_sync_message,omitempty"`
}

type BackupScheduleConfig struct {
	Enabled        bool                  `json:"enabled"`
	Frequency      string                `json:"frequency"`        // "daily" or "weekly" (kept for backward compatibility)
	BackupsPerWeek int                   `json:"backups_per_week"` // 1..7 backups per week
	Weekdays       []int                 `json:"weekdays"`         // 0=Sun .. 6=Sat
	Hour           int                   `json:"hour"`
	Minute         int                   `json:"minute"`
	Retention      int                   `json:"retention"`
	Scope          string                `json:"scope"` // "sites" or "full"
	IncludeFiles   bool                  `json:"include_files"`
	IncludeDB      bool                  `json:"include_db"`
	RemoteSSH      RemoteSSHBackupConfig `json:"remote_ssh"`
	LastRunAt      string                `json:"last_run_at,omitempty"`
	LastStatus     string                `json:"last_status,omitempty"`
	LastLog        string                `json:"last_log,omitempty"`
}

type HostnameConfig struct {
	Domain       string `json:"domain"`
	SSLEnabled   bool   `json:"ssl_enabled"`
	ForceHTTPS   bool   `json:"force_https"`
	SSLIssuer    string `json:"ssl_issuer,omitempty"`
	SSLExpiresAt string `json:"ssl_expires_at,omitempty"`
	Email        string `json:"email,omitempty"`
	SyncPureFTPd bool   `json:"sync_pureftpd"`
	UpdatedAt    string `json:"updated_at,omitempty"`
}

type State struct {
	Admin          Admin                `json:"admin"`
	WebEngine      string               `json:"web_engine"` // "nginx", "openlitespeed", or "litespeed"
	HostnameConfig HostnameConfig       `json:"hostname_config"`
	AutoSSL        AutoSSLConfig        `json:"autossl"`
	BackupSchedule BackupScheduleConfig `json:"backup_schedule"`
	Sites          []Site               `json:"sites"`
	Databases      []Database           `json:"databases"`
	PostgresDBs    []PostgresDB         `json:"postgres_dbs,omitempty"`
	MailAccounts   []MailAccount        `json:"mail_accounts,omitempty"`
	MailAliases    []MailAlias          `json:"mail_aliases,omitempty"`
	FTPAccounts    []FTPAccount         `json:"ftp_accounts"`
	PanelUsers     []PanelUser          `json:"panel_users"`
	CronJobs       []CronJob            `json:"cron_jobs"`
	DNSZones       []DNSZone            `json:"dns_zones"`
	Backups        []BackupRecord       `json:"backups"`
	Activities     []Activity           `json:"activities"`
}

type Store struct {
	path  string
	mu    sync.RWMutex
	state State
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0750); err != nil {
		return nil, err
	}
	s := &Store{
		path: filepath.Join(dataDir, "state.json"),
		state: State{
			WebEngine: "nginx",
			AutoSSL: AutoSSLConfig{
				Enabled:       true,
				DailyHour:     3,
				DailyMinute:   15,
				AutoIssueNew:  true,
				ForceHTTPSNew: true,
			},
			BackupSchedule: BackupScheduleConfig{
				Enabled:      false,
				Frequency:    "daily",
				Hour:         2,
				Minute:       30,
				Retention:    7,
				Scope:        "sites",
				IncludeFiles: true,
				IncludeDB:    true,
			},
			Sites:       []Site{},
			Databases:   []Database{},
			FTPAccounts: []FTPAccount{},
			PanelUsers:  []PanelUser{},
			CronJobs:    []CronJob{},
			DNSZones:    []DNSZone{},
			Backups:     []BackupRecord{},
			Activities:  []Activity{},
		},
	}
	if b, err := os.ReadFile(s.path); err == nil && len(b) > 0 {
		if err := json.Unmarshal(b, &s.state); err != nil {
			return nil, err
		}
		// Enable AutoSSL by default when upgrading from a previous state.json without autossl block
		if !strings.Contains(string(b), `"autossl"`) {
			s.state.AutoSSL = AutoSSLConfig{
				Enabled:       true,
				DailyHour:     3,
				DailyMinute:   15,
				AutoIssueNew:  true,
				ForceHTTPSNew: true,
			}
		}
		if !strings.Contains(string(b), `"backup_schedule"`) {
			s.state.BackupSchedule = BackupScheduleConfig{
				Enabled:      false,
				Frequency:    "daily",
				Hour:         2,
				Minute:       30,
				Retention:    7,
				Scope:        "sites",
				IncludeFiles: true,
				IncludeDB:    true,
			}
		}
	}
	if s.state.WebEngine == "" {
		s.state.WebEngine = "nginx"
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) HasAdmin() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Admin.Username != "" && s.state.Admin.PasswordHash != ""
}

func (s *Store) GetAdmin() Admin {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Admin
}

func (s *Store) SetAdmin(username, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Admin = Admin{
		Username:     username,
		PasswordHash: hash,
		UpdatedAt:    time.Now(),
	}
	return s.saveLocked()
}

func (s *Store) ListSites() []Site {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Site, len(s.state.Sites))
	copy(out, s.state.Sites)
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *Store) GetSite(id string) (Site, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, st := range s.state.Sites {
		if st.ID == id || st.Domain == id {
			return st, true
		}
	}
	return Site{}, false
}

func (s *Store) UpsertSite(site Site) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Sites {
		if s.state.Sites[i].ID == site.ID {
			site.UpdatedAt = time.Now()
			s.state.Sites[i] = site
			return s.saveLocked()
		}
	}
	s.state.Sites = append(s.state.Sites, site)
	return s.saveLocked()
}

func (s *Store) DeleteSite(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, st := range s.state.Sites {
		if st.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return errors.New("site not found")
	}
	s.state.Sites = append(s.state.Sites[:idx], s.state.Sites[idx+1:]...)
	return s.saveLocked()
}

func (s *Store) ListDatabases() []Database {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Database, len(s.state.Databases))
	copy(out, s.state.Databases)
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *Store) AddDatabase(db Database) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Databases {
		if s.state.Databases[i].Name == db.Name {
			db.ID = s.state.Databases[i].ID
			s.state.Databases[i] = db
			return s.saveLocked()
		}
	}
	s.state.Databases = append(s.state.Databases, db)
	return s.saveLocked()
}

func (s *Store) UpdateDatabase(db Database) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Databases {
		if s.state.Databases[i].ID == db.ID {
			s.state.Databases[i] = db
			return s.saveLocked()
		}
	}
	return errors.New("database not found")
}

func (s *Store) GetDatabase(id string) (Database, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, db := range s.state.Databases {
		if db.ID == id || db.Name == id {
			return db, true
		}
	}
	return Database{}, false
}

func (s *Store) DeleteDatabase(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, db := range s.state.Databases {
		if db.ID == id {
			s.state.Databases = append(s.state.Databases[:i], s.state.Databases[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("database not found")
}

func (s *Store) LogActivity(action, target, status, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	act := Activity{
		ID:        time.Now().Format("20060102150405.000"),
		Action:    action,
		Target:    target,
		Status:    status,
		Detail:    detail,
		CreatedAt: time.Now(),
	}
	s.state.Activities = append([]Activity{act}, s.state.Activities...)
	if len(s.state.Activities) > 100 {
		s.state.Activities = s.state.Activities[:100]
	}
	_ = s.saveLocked()
}

func (s *Store) GetWebEngine() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state.WebEngine == "" {
		return "nginx"
	}
	return s.state.WebEngine
}

func (s *Store) SetWebEngine(engine string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.WebEngine = engine
	return s.saveLocked()
}

func (s *Store) ListCronJobs(siteID string) []CronJob {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CronJob, 0, len(s.state.CronJobs))
	for _, c := range s.state.CronJobs {
		if siteID != "" && c.SiteID != siteID {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *Store) GetCronJob(id string) (CronJob, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.state.CronJobs {
		if c.ID == id {
			return c, true
		}
	}
	return CronJob{}, false
}

func (s *Store) UpsertCronJob(job CronJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.CronJobs {
		if s.state.CronJobs[i].ID == job.ID {
			job.UpdatedAt = time.Now()
			s.state.CronJobs[i] = job
			return s.saveLocked()
		}
	}
	s.state.CronJobs = append(s.state.CronJobs, job)
	return s.saveLocked()
}

func (s *Store) DeleteCronJob(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.state.CronJobs {
		if c.ID == id {
			s.state.CronJobs = append(s.state.CronJobs[:i], s.state.CronJobs[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("cron job bulunamadi")
}

func (s *Store) DeleteCronJobsBySite(siteID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := make([]CronJob, 0, len(s.state.CronJobs))
	for _, c := range s.state.CronJobs {
		if c.SiteID != siteID {
			filtered = append(filtered, c)
		}
	}
	s.state.CronJobs = filtered
	return s.saveLocked()
}

func (s *Store) GetAutoSSL() AutoSSLConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.AutoSSL
}

func (s *Store) SetAutoSSL(cfg AutoSSLConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.AutoSSL = cfg
	return s.saveLocked()
}

func (s *Store) ListFTPAccounts(siteID string) []FTPAccount {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FTPAccount, 0, len(s.state.FTPAccounts))
	for _, a := range s.state.FTPAccounts {
		if siteID != "" && a.SiteID != siteID {
			continue
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *Store) GetFTPAccount(id string) (FTPAccount, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.state.FTPAccounts {
		if a.ID == id || a.Username == id {
			return a, true
		}
	}
	return FTPAccount{}, false
}

func (s *Store) AddFTPAccount(acc FTPAccount) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.FTPAccounts = append(s.state.FTPAccounts, acc)
	return s.saveLocked()
}

func (s *Store) DeleteFTPAccount(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.state.FTPAccounts {
		if a.ID == id {
			s.state.FTPAccounts = append(s.state.FTPAccounts[:i], s.state.FTPAccounts[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("FTP hesabi bulunamadi")
}

func (s *Store) ListPanelUsers(siteID string) []PanelUser {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PanelUser, 0, len(s.state.PanelUsers))
	for _, u := range s.state.PanelUsers {
		if siteID != "" && u.SiteID != siteID {
			continue
		}
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *Store) GetPanelUserByUsername(username string) (PanelUser, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.state.PanelUsers {
		if strings.EqualFold(u.Username, username) {
			return u, true
		}
	}
	return PanelUser{}, false
}

func (s *Store) GetPanelUser(id string) (PanelUser, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.state.PanelUsers {
		if u.ID == id {
			return u, true
		}
	}
	return PanelUser{}, false
}

func (s *Store) UpsertPanelUser(u PanelUser) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.PanelUsers {
		if s.state.PanelUsers[i].ID != u.ID && strings.EqualFold(s.state.PanelUsers[i].Username, u.Username) {
			return errors.New("username already in use")
		}
		if s.state.PanelUsers[i].ID == u.ID {
			u.UpdatedAt = time.Now()
			s.state.PanelUsers[i] = u
			return s.saveLocked()
		}
	}
	s.state.PanelUsers = append(s.state.PanelUsers, u)
	return s.saveLocked()
}

func (s *Store) DeletePanelUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, u := range s.state.PanelUsers {
		if u.ID == id {
			s.state.PanelUsers = append(s.state.PanelUsers[:i], s.state.PanelUsers[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("panel kullanicisi bulunamadi")
}

func (s *Store) DeletePanelUsersBySite(siteID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := make([]PanelUser, 0, len(s.state.PanelUsers))
	for _, u := range s.state.PanelUsers {
		if u.SiteID != siteID {
			filtered = append(filtered, u)
		}
	}
	s.state.PanelUsers = filtered
	return s.saveLocked()
}

func (s *Store) ListActivities(limit int) []Activity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.state.Activities) {
		limit = len(s.state.Activities)
	}
	out := make([]Activity, limit)
	copy(out, s.state.Activities[:limit])
	return out
}

func (s *Store) ListDNSZones(siteID string) []DNSZone {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DNSZone, 0, len(s.state.DNSZones))
	for _, z := range s.state.DNSZones {
		if siteID != "" && z.SiteID != siteID {
			continue
		}
		zc := z
		zc.Records = make([]DNSRecord, len(z.Records))
		copy(zc.Records, z.Records)
		out = append(out, zc)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Domain < out[j].Domain
	})
	return out
}

func (s *Store) GetDNSZone(idOrDomain string) (DNSZone, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, z := range s.state.DNSZones {
		if z.ID == idOrDomain || strings.EqualFold(z.Domain, idOrDomain) {
			zc := z
			zc.Records = make([]DNSRecord, len(z.Records))
			copy(zc.Records, z.Records)
			return zc, true
		}
	}
	return DNSZone{}, false
}

func (s *Store) UpsertDNSZone(zone DNSZone) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i := range s.state.DNSZones {
		if s.state.DNSZones[i].ID == zone.ID || strings.EqualFold(s.state.DNSZones[i].Domain, zone.Domain) {
			zone.ID = s.state.DNSZones[i].ID
			zone.CreatedAt = s.state.DNSZones[i].CreatedAt
			zone.UpdatedAt = now
			s.state.DNSZones[i] = zone
			return s.saveLocked()
		}
	}
	if zone.CreatedAt.IsZero() {
		zone.CreatedAt = now
	}
	zone.UpdatedAt = now
	s.state.DNSZones = append(s.state.DNSZones, zone)
	return s.saveLocked()
}

func (s *Store) DeleteDNSZone(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, z := range s.state.DNSZones {
		if z.ID == id || strings.EqualFold(z.Domain, id) {
			s.state.DNSZones = append(s.state.DNSZones[:i], s.state.DNSZones[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("DNS zone not found")
}

func (s *Store) ListBackups(siteID string) []BackupRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]BackupRecord, 0, len(s.state.Backups))
	for _, b := range s.state.Backups {
		if siteID != "" && b.SiteID != siteID {
			continue
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *Store) GetBackup(id string) (BackupRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, b := range s.state.Backups {
		if b.ID == id {
			return b, true
		}
	}
	return BackupRecord{}, false
}

func (s *Store) AddBackup(rec BackupRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Backups = append([]BackupRecord{rec}, s.state.Backups...)
	return s.saveLocked()
}

func (s *Store) DeleteBackup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, b := range s.state.Backups {
		if b.ID == id {
			s.state.Backups = append(s.state.Backups[:i], s.state.Backups[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("backup not found")
}

func DefaultWeekdaysForCount(count int) []int {
	switch count {
	case 1:
		return []int{0} // Sun
	case 2:
		return []int{1, 4} // Mon, Thu
	case 3:
		return []int{1, 3, 5} // Mon, Wed, Fri
	case 4:
		return []int{0, 1, 3, 5} // Sun, Mon, Wed, Fri
	case 5:
		return []int{1, 2, 3, 4, 5} // Mon-Fri
	case 6:
		return []int{1, 2, 3, 4, 5, 6} // Mon-Sat
	default:
		return []int{0, 1, 2, 3, 4, 5, 6} // Daily (7/week)
	}
}

func (s *Store) GetBackupSchedule() BackupScheduleConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.state.BackupSchedule
	if cfg.Frequency == "" {
		cfg.Frequency = "daily"
	}
	if cfg.BackupsPerWeek < 1 || cfg.BackupsPerWeek > 7 {
		if cfg.Frequency == "weekly" {
			cfg.BackupsPerWeek = 1
		} else {
			cfg.BackupsPerWeek = 7
		}
	}
	if len(cfg.Weekdays) == 0 {
		cfg.Weekdays = DefaultWeekdaysForCount(cfg.BackupsPerWeek)
	}
	if cfg.Retention <= 0 {
		cfg.Retention = 7
	}
	if cfg.Scope == "" {
		cfg.Scope = "sites"
	}
	if cfg.RemoteSSH.Port <= 0 {
		cfg.RemoteSSH.Port = 22
	}
	if cfg.RemoteSSH.AuthType == "" {
		cfg.RemoteSSH.AuthType = "password"
	}
	if cfg.RemoteSSH.RemoteDir == "" {
		cfg.RemoteSSH.RemoteDir = "/var/backups/velopanel-remote"
	}
	if cfg.RemoteSSH.RemoteKeep <= 0 {
		cfg.RemoteSSH.RemoteKeep = 1
	}
	return cfg
}

func (s *Store) SetBackupSchedule(cfg BackupScheduleConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.BackupSchedule = cfg
	return s.saveLocked()
}

func (s *Store) GetHostnameConfig() HostnameConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.HostnameConfig
}

func (s *Store) SetHostnameConfig(cfg HostnameConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg.UpdatedAt = time.Now().Format("2006-01-02 15:04:05")
	s.state.HostnameConfig = cfg
	return s.saveLocked()
}

// PostgreSQL Databases CRUD
func (s *Store) ListPostgresDBs() []PostgresDB {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PostgresDB, len(s.state.PostgresDBs))
	copy(out, s.state.PostgresDBs)
	return out
}

func (s *Store) GetPostgresDB(id string) (PostgresDB, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, db := range s.state.PostgresDBs {
		if db.ID == id {
			return db, true
		}
	}
	return PostgresDB{}, false
}

func (s *Store) AddPostgresDB(db PostgresDB) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.state.PostgresDBs {
		if strings.EqualFold(existing.Name, db.Name) {
			return errors.New("bu isimde bir PostgreSQL veritabani zaten mevcut")
		}
	}
	s.state.PostgresDBs = append(s.state.PostgresDBs, db)
	return s.saveLocked()
}

func (s *Store) DeletePostgresDB(id string) (PostgresDB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, db := range s.state.PostgresDBs {
		if db.ID == id {
			s.state.PostgresDBs = append(s.state.PostgresDBs[:i], s.state.PostgresDBs[i+1:]...)
			return db, s.saveLocked()
		}
	}
	return PostgresDB{}, errors.New("PostgreSQL veritabani bulunamadi")
}

// Mail Accounts CRUD
func (s *Store) ListMailAccounts() []MailAccount {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]MailAccount, len(s.state.MailAccounts))
	copy(out, s.state.MailAccounts)
	return out
}

func (s *Store) GetMailAccount(id string) (MailAccount, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, acc := range s.state.MailAccounts {
		if acc.ID == id {
			return acc, true
		}
	}
	return MailAccount{}, false
}

func (s *Store) UpsertMailAccount(acc MailAccount) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, existing := range s.state.MailAccounts {
		if existing.ID == acc.ID {
			s.state.MailAccounts[i] = acc
			return s.saveLocked()
		}
		if strings.EqualFold(existing.Email, acc.Email) {
			return errors.New("bu e-posta hesabi zaten mevcut")
		}
	}
	s.state.MailAccounts = append(s.state.MailAccounts, acc)
	return s.saveLocked()
}

func (s *Store) DeleteMailAccount(id string) (MailAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, acc := range s.state.MailAccounts {
		if acc.ID == id {
			s.state.MailAccounts = append(s.state.MailAccounts[:i], s.state.MailAccounts[i+1:]...)
			return acc, s.saveLocked()
		}
	}
	return MailAccount{}, errors.New("e-posta hesabi bulunamadi")
}

// Mail Aliases / Forwarders CRUD
func (s *Store) ListMailAliases() []MailAlias {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]MailAlias, len(s.state.MailAliases))
	copy(out, s.state.MailAliases)
	return out
}

func (s *Store) AddMailAlias(al MailAlias) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.state.MailAliases {
		if strings.EqualFold(existing.Source, al.Source) && strings.EqualFold(existing.Destination, al.Destination) {
			return errors.New("bu yonlendirme zaten tanimli")
		}
	}
	s.state.MailAliases = append(s.state.MailAliases, al)
	return s.saveLocked()
}

func (s *Store) DeleteMailAlias(id string) (MailAlias, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, al := range s.state.MailAliases {
		if al.ID == id {
			s.state.MailAliases = append(s.state.MailAliases[:i], s.state.MailAliases[i+1:]...)
			return al, s.saveLocked()
		}
	}
	return MailAlias{}, errors.New("e-posta yonlendirmesi bulunamadi")
}
