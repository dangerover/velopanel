package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"velopanel/internal/auth"
	"velopanel/internal/autossl"
	"velopanel/internal/backup"
	"velopanel/internal/config"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type panelModeCtxKey struct{}

// WithPanelMode tags requests arriving on a specific listener as "admin" (VeloPanel :8080/:8443)
// or "hosting" (VeloHost dedicated Hosting Panel :2082/:2083).
func WithPanelMode(mode string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), panelModeCtxKey{}, mode)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func panelModeFromRequest(r *http.Request) string {
	if r != nil {
		if v, ok := r.Context().Value(panelModeCtxKey{}).(string); ok && (v == "hosting" || v == "admin") {
			return v
		}
	}
	return "admin"
}

type Server struct {
	webMu    sync.Mutex
	deployMu sync.Mutex
	access   Access
	hosting  HostingService
	alerts   NotifyService
	cfg      *config.Config
	store    *store.Store
	auth     *auth.Manager
	driver   driver.Driver
	autossl  *autossl.Service
	backup   *backup.Scheduler
	uiFS     fs.FS
}

func NewServer(cfg *config.Config, st *store.Store, am *auth.Manager, drv driver.Driver, autoSSL *autossl.Service, bkp *backup.Scheduler, uiFS fs.FS) *Server {
	return &Server{
		cfg:     cfg,
		store:   st,
		auth:    am,
		driver:  drv,
		autossl: autoSSL,
		backup:  bkp,
		uiFS:    uiFS,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/audit", s.requireAdmin(s.auditView))
	mux.HandleFunc("POST /api/fleet/reload", s.requireAdmin(s.fleetReload))
	mux.HandleFunc("POST /api/v1/nginx/reload", scopedToken("VP_FLEET_TOKEN", s.reloadNginx))
	mux.HandleFunc("POST /api/hosting/clients", s.requireAuth(s.resellerClients))
	mux.HandleFunc("GET /api/fleet", s.requireAdmin(s.fleet))
	mux.HandleFunc("GET /api/v1/metrics", scopedToken("VP_METRICS_TOKEN", s.peerMetrics))
	mux.HandleFunc("POST /api/v1/provision", scopedToken("VP_BILLING_TOKEN", s.provision))
	mux.HandleFunc("POST /api/tools", s.requireAdmin(s.tools))
	mux.HandleFunc("POST /api/hosting/switch", s.requireAuth(s.switchSite))
	mux.HandleFunc("GET /api/account", s.requireAuth(s.accountView))
	mux.HandleFunc("POST /api/account", s.requireAuth(s.accountView))
	mux.HandleFunc("GET /api/alerts", s.requireAdmin(s.alertsView))
	mux.HandleFunc("GET /api/hosting", s.requireAuth(s.hostingView))
	mux.HandleFunc("POST /api/hosting", s.requireAdmin(s.hostingEdit))

	// Public auth & health routes
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.handleMe)

	// Authenticated self-service routes
	mux.HandleFunc("POST /api/auth/password", s.requireAuth(s.handleChangePassword))
	mux.HandleFunc("GET /api/phpmyadmin/status", s.requireAuth(s.handlePhpMyAdminStatus))

	// Root / Admin-only System & Server Management
	mux.HandleFunc("GET /api/system/metrics", s.requireAdmin(s.handleMetrics))
	mux.HandleFunc("GET /api/system/monitor", s.requireAdmin(s.handleLiveMonitor))
	mux.HandleFunc("POST /api/system/services/{name}/restart", s.requireAdmin(s.handleRestartService))
	mux.HandleFunc("POST /api/system/power", s.requireAdmin(s.handleSystemPower))
	mux.HandleFunc("POST /api/system/root-password", s.requireAdmin(s.handleChangeRootPassword))
	mux.HandleFunc("GET /api/system/activities", s.requireAdmin(s.handleActivities))
	mux.HandleFunc("GET /api/system/hostname", s.requireAdmin(s.handleGetHostname))
	mux.HandleFunc("PUT /api/system/hostname", s.requireAdmin(s.handleUpdateHostname))
	mux.HandleFunc("POST /api/system/hostname/ssl/issue", s.requireAdmin(s.handleIssueHostnameSSL))
	mux.HandleFunc("POST /api/system/hostname/ssl/renew", s.requireAdmin(s.handleRenewHostnameSSL))
	mux.HandleFunc("DELETE /api/system/hostname/ssl", s.requireAdmin(s.handleRemoveHostnameSSL))

	// Root / Admin-only Site Panel Users CRUD
	mux.HandleFunc("GET /api/users", s.requireAdmin(s.handleListPanelUsers))
	mux.HandleFunc("POST /api/users", s.requireAdmin(s.handleCreatePanelUser))
	mux.HandleFunc("PUT /api/users/{id}", s.requireAdmin(s.handleUpdatePanelUser))
	mux.HandleFunc("DELETE /api/users/{id}", s.requireAdmin(s.handleDeletePanelUser))

	// Sites (Admin: all; Site user: own site with RBAC permissions)
	mux.HandleFunc("GET /api/sites", s.requireAuth(s.handleListSites))
	mux.HandleFunc("POST /api/sites", s.requireAdmin(s.handleCreateSite))
	mux.HandleFunc("GET /api/sites/{id}", s.requireSitePerm("view", s.handleGetSite))
	mux.HandleFunc("PUT /api/sites/{id}", s.requireSitePerm("view", s.handleUpdateSite))
	mux.HandleFunc("DELETE /api/sites/{id}", s.requireAdmin(s.handleDeleteSite))
	mux.HandleFunc("POST /api/sites/{id}/ssl/issue", s.requireSitePerm("ssl", s.handleIssueSSL))
	mux.HandleFunc("POST /api/sites/{id}/ssl/renew", s.requireSitePerm("ssl", s.handleRenewSSL))
	mux.HandleFunc("DELETE /api/sites/{id}/ssl", s.requireSitePerm("ssl", s.handleRemoveSSL))
	mux.HandleFunc("GET /api/sites/{id}/nginx", s.requireSitePerm("vhost", s.handleGetNginx))
	mux.HandleFunc("PUT /api/sites/{id}/nginx", s.requireSitePerm("vhost", s.handleSaveNginx))
	mux.HandleFunc("GET /api/sites/{id}/logs", s.requireSitePerm("logs", s.handleGetLogs))
	mux.HandleFunc("DELETE /api/sites/{id}/logs", s.requireSitePerm("logs", s.handleClearLogs))
	mux.HandleFunc("POST /api/sites/{id}/wordpress", s.requireSitePerm("files", s.handleInstallWordPress))
	mux.HandleFunc("POST /api/sites/{id}/permissions", s.requireSitePerm("files", s.handleFixPermissions))

	// Node.js Application Manager (per-site systemd, npm, logs, env)
	mux.HandleFunc("GET /api/sites/{id}/node/status", s.requireSitePerm("node", s.handleGetNodeStatus))
	mux.HandleFunc("PUT /api/sites/{id}/node/config", s.requireSitePerm("node", s.handleUpdateNodeConfig))
	mux.HandleFunc("POST /api/sites/{id}/node/control", s.requireSitePerm("node", s.handleControlNodeApp))
	mux.HandleFunc("POST /api/sites/{id}/node/npm", s.requireSitePerm("node", s.handleRunNodeNPM))
	mux.HandleFunc("GET /api/sites/{id}/node/logs", s.requireSitePerm("node", s.handleGetNodeLogs))

	// Site File Manager (requires files permission)
	mux.HandleFunc("GET /api/sites/{id}/files", s.requireSitePerm("files", s.handleListFiles))
	mux.HandleFunc("GET /api/sites/{id}/files/read", s.requireSitePerm("files", s.handleReadFile))
	mux.HandleFunc("POST /api/sites/{id}/files/write", s.requireSitePerm("files", s.handleWriteFile))
	mux.HandleFunc("POST /api/sites/{id}/files/mkdir", s.requireSitePerm("files", s.handleMkdir))
	mux.HandleFunc("POST /api/sites/{id}/files/upload", s.requireSitePerm("files", s.handleUploadFile))
	mux.HandleFunc("POST /api/sites/{id}/files/unzip", s.requireSitePerm("files", s.handleUnzipFile))
	mux.HandleFunc("POST /api/sites/{id}/files/rename", s.requireSitePerm("files", s.handleRenameFile))
	mux.HandleFunc("DELETE /api/sites/{id}/files", s.requireSitePerm("files", s.handleDeleteFile))

	// Global Multi-PHP (Admin only)
	mux.HandleFunc("GET /api/php", s.requireAdmin(s.handleListPHP))
	mux.HandleFunc("GET /api/php/install-status", s.requireAdmin(s.handlePHPInstallStatus))
	mux.HandleFunc("POST /api/php/{version}/install", s.requireAdmin(s.handleInstallPHP))
	mux.HandleFunc("PUT /api/php/{version}/ini", s.requireAdmin(s.handleUpdatePHPIni))
	mux.HandleFunc("POST /api/php/{version}/restart", s.requireAdmin(s.handleRestartPHP))

	// Databases (Scoped inside handler for site users)
	mux.HandleFunc("GET /api/databases", s.requireAuth(s.handleListDatabases))
	mux.HandleFunc("POST /api/databases", s.requireAuth(s.handleCreateDatabase))
	mux.HandleFunc("PUT /api/databases/{id}/password", s.requireAuth(s.handleChangeDatabasePassword))
	mux.HandleFunc("PUT /api/databases/{id}/site", s.requireAdmin(s.handleUpdateDatabaseSite))
	mux.HandleFunc("GET /api/databases/{id}/export", s.requireAuth(s.handleExportDatabase))
	mux.HandleFunc("DELETE /api/databases/{id}", s.requireAuth(s.handleDeleteDatabase))

	// Web Server Engine, OpenLiteSpeed & LiteSpeed Enterprise (Admin only)
	mux.HandleFunc("GET /api/litespeed/status", s.requireAdmin(s.handleLiteSpeedStatus))
	mux.HandleFunc("POST /api/litespeed/install", s.requireAdmin(s.handleLiteSpeedInstall))
	mux.HandleFunc("POST /api/litespeed/license/apply", s.requireAdmin(s.handleLiteSpeedLicenseApply))
	mux.HandleFunc("POST /api/litespeed/license/verify", s.requireAdmin(s.handleLiteSpeedLicenseVerify))
	mux.HandleFunc("POST /api/litespeed/license/migrate", s.requireAdmin(s.handleLiteSpeedLicenseMigrate))
	mux.HandleFunc("POST /api/litespeed/control", s.requireAdmin(s.handleLiteSpeedControl))
	mux.HandleFunc("POST /api/openlitespeed/install", s.requireAdmin(s.handleOpenLiteSpeedInstall))
	mux.HandleFunc("POST /api/openlitespeed/control", s.requireAdmin(s.handleOpenLiteSpeedControl))
	mux.HandleFunc("POST /api/webserver/switch", s.requireAdmin(s.handleSwitchWebEngine))

	// Cron Jobs (Scoped inside handler for site users; root user blocked for site users)
	mux.HandleFunc("GET /api/crons", s.requireAuth(s.handleListCrons))
	mux.HandleFunc("POST /api/crons", s.requireAuth(s.handleCreateCron))
	mux.HandleFunc("PUT /api/crons/{id}", s.requireAuth(s.handleUpdateCron))
	mux.HandleFunc("DELETE /api/crons/{id}", s.requireAuth(s.handleDeleteCron))
	mux.HandleFunc("POST /api/crons/{id}/run", s.requireAuth(s.handleRunCronNow))
	mux.HandleFunc("GET /api/crons/{id}/log", s.requireAuth(s.handleGetCronLog))

	// System & Stack Updates (Admin only)
	mux.HandleFunc("GET /api/updates/status", s.requireAdmin(s.handleUpdatesStatus))
	mux.HandleFunc("POST /api/updates/check", s.requireAdmin(s.handleUpdatesCheck))
	mux.HandleFunc("POST /api/updates/apply", s.requireAdmin(s.handleUpdatesApply))
	mux.HandleFunc("POST /api/updates/reboot", s.requireAdmin(s.handleSystemReboot))

	// AutoSSL Daily Module (Admin only)
	mux.HandleFunc("GET /api/autossl/status", s.requireAdmin(s.handleAutoSSLStatus))
	mux.HandleFunc("PUT /api/autossl/config", s.requireAdmin(s.handleUpdateAutoSSLConfig))
	mux.HandleFunc("POST /api/autossl/run", s.requireAdmin(s.handleRunAutoSSL))

	// FTP Accounts (Scoped inside handler for site users)
	mux.HandleFunc("GET /api/ftp", s.requireAuth(s.handleListFTP))
	mux.HandleFunc("POST /api/ftp", s.requireAuth(s.handleCreateFTP))
	mux.HandleFunc("PUT /api/ftp/{id}/password", s.requireAuth(s.handleChangeFTPPassword))
	mux.HandleFunc("DELETE /api/ftp/{id}", s.requireAuth(s.handleDeleteFTP))

	// DNS Management (BIND9 Authoritative Zones & Records)
	mux.HandleFunc("GET /api/dns/status", s.requireAuth(s.handleDNSStatus))
	mux.HandleFunc("POST /api/dns/install", s.requireAdmin(s.handleDNSInstall))
	mux.HandleFunc("POST /api/dns/control", s.requireAdmin(s.handleDNSControl))
	mux.HandleFunc("POST /api/dns/zones", s.requireAuth(s.handleCreateDNSZone))
	mux.HandleFunc("DELETE /api/dns/zones/{id}", s.requireAuth(s.handleDeleteDNSZone))
	mux.HandleFunc("POST /api/dns/zones/{id}/records", s.requireAuth(s.handleAddDNSRecord))
	mux.HandleFunc("PUT /api/dns/zones/{id}/records/{recId}", s.requireAuth(s.handleUpdateDNSRecord))
	mux.HandleFunc("DELETE /api/dns/zones/{id}/records/{recId}", s.requireAuth(s.handleDeleteDNSRecord))
	mux.HandleFunc("GET /api/dns/lookup", s.requireAuth(s.handleDNSLookup))

	// Security Center (UFW Firewall, Fail2ban, Hardening Audit — Admin only)
	mux.HandleFunc("GET /api/security/status", s.requireAdmin(s.handleSecurityStatus))
	mux.HandleFunc("POST /api/security/firewall", s.requireAdmin(s.handleFirewallAdd))
	mux.HandleFunc("DELETE /api/security/firewall/{index}", s.requireAdmin(s.handleFirewallDelete))
	mux.HandleFunc("POST /api/security/ban", s.requireAdmin(s.handleSecurityBanIP))
	mux.HandleFunc("POST /api/security/unban", s.requireAdmin(s.handleSecurityUnbanIP))
	mux.HandleFunc("POST /api/security/harden", s.requireAdmin(s.handleSecurityHarden))

	// Backup & Restore Manager (Site-scoped for customers, Full + Schedule + Remote SSH for Admin)
	mux.HandleFunc("GET /api/backups", s.requireAuth(s.handleListBackups))
	mux.HandleFunc("POST /api/backups", s.requireAuth(s.handleCreateBackup))
	mux.HandleFunc("POST /api/backups/upload-restore", s.requireAuth(s.handleUploadAndRestoreBackup))
	mux.HandleFunc("GET /api/backups/{id}/download", s.requireAuth(s.handleDownloadBackup))
	mux.HandleFunc("POST /api/backups/{id}/restore", s.requireAuth(s.handleRestoreBackup))
	mux.HandleFunc("DELETE /api/backups/{id}", s.requireAuth(s.handleDeleteBackup))
	mux.HandleFunc("PUT /api/backups/schedule", s.requireAdmin(s.handleUpdateBackupSchedule))
	mux.HandleFunc("POST /api/backups/run-scheduled", s.requireAdmin(s.handleRunScheduledBackup))
	mux.HandleFunc("POST /api/backups/stop-scheduled", s.requireAdmin(s.handleStopScheduledBackup))
	mux.HandleFunc("POST /api/backups/remote/test", s.requireAdmin(s.handleTestRemoteSSHBackup))
	mux.HandleFunc("GET /api/backups/remote/list", s.requireAdmin(s.handleListRemoteSSHBackups))
	mux.HandleFunc("POST /api/backups/remote/restore", s.requireAdmin(s.handleRestoreRemoteSSHBackup))

	// Cache Services (Redis & Memcached — Admin only)
	mux.HandleFunc("GET /api/cache/status", s.requireAdmin(s.handleCacheStatus))
	mux.HandleFunc("POST /api/cache/install", s.requireAdmin(s.handleCacheInstall))
	mux.HandleFunc("POST /api/cache/control", s.requireAdmin(s.handleCacheControl))
	mux.HandleFunc("PUT /api/cache/config", s.requireAdmin(s.handleCacheConfig))

	// PostgreSQL Server & Databases (Admin for install/control; Auth + site-scoped for databases)
	mux.HandleFunc("GET /api/postgres/status", s.requireAuth(s.handlePostgresStatus))
	mux.HandleFunc("POST /api/postgres/install", s.requireAdmin(s.handlePostgresInstall))
	mux.HandleFunc("POST /api/postgres/control", s.requireAdmin(s.handlePostgresControl))
	mux.HandleFunc("GET /api/postgres/databases", s.requireAuth(s.handleListPostgresDBs))
	mux.HandleFunc("POST /api/postgres/databases", s.requireAuth(s.handleCreatePostgresDB))
	mux.HandleFunc("PUT /api/postgres/databases/{id}/password", s.requireAuth(s.handleChangePostgresPassword))
	mux.HandleFunc("GET /api/postgres/databases/{id}/export", s.requireAuth(s.handleExportPostgresDB))
	mux.HandleFunc("DELETE /api/postgres/databases/{id}", s.requireAuth(s.handleDeletePostgresDB))

	// Email Server (Postfix + Dovecot + OpenDKIM — Admin for install/control; Auth + domain-scoped for accounts/aliases/DNS)
	mux.HandleFunc("GET /api/mail/status", s.requireAuth(s.handleMailStatus))
	mux.HandleFunc("POST /api/mail/install", s.requireAdmin(s.handleMailInstall))
	mux.HandleFunc("POST /api/mail/control", s.requireAdmin(s.handleMailControl))
	mux.HandleFunc("GET /api/mail/accounts", s.requireAuth(s.handleListMailAccounts))
	mux.HandleFunc("POST /api/mail/accounts", s.requireAuth(s.handleCreateMailAccount))
	mux.HandleFunc("PUT /api/mail/accounts/{id}", s.requireAuth(s.handleUpdateMailPassword))
	mux.HandleFunc("DELETE /api/mail/accounts/{id}", s.requireAuth(s.handleDeleteMailAccount))
	mux.HandleFunc("POST /api/mail/aliases", s.requireAuth(s.handleCreateMailAlias))
	mux.HandleFunc("DELETE /api/mail/aliases/{id}", s.requireAuth(s.handleDeleteMailAlias))
	mux.HandleFunc("GET /api/mail/dns/{domain}", s.requireAuth(s.handleMailDomainDNS))
	mux.HandleFunc("POST /api/mail/dns/{domain}/apply", s.requireAuth(s.handleApplyMailDomainDNS))

	// Site Redirects (301/302) & Directory Privacy (.htpasswd)
	mux.HandleFunc("POST /api/sites/{id}/redirects", s.requireSitePerm("php", s.handleAddSiteRedirect))
	mux.HandleFunc("DELETE /api/sites/{id}/redirects/{rid}", s.requireSitePerm("php", s.handleDeleteSiteRedirect))
	mux.HandleFunc("POST /api/sites/{id}/protected-dirs", s.requireSitePerm("files", s.handleUpsertProtectedDir))
	mux.HandleFunc("DELETE /api/sites/{id}/protected-dirs/{did}", s.requireSitePerm("files", s.handleDeleteProtectedDir))
	mux.HandleFunc("DELETE /api/sites/{id}/protected-dirs/{did}/users/{username}", s.requireSitePerm("files", s.handleDeleteProtectedDirUser))

	// Built-in Web Apps: Webmail (SnappyMail :8082) & Adminer (PostgreSQL/MySQL :8083)
	mux.HandleFunc("GET /api/webmail/status", s.requireAuth(s.handleWebmailStatus))
	mux.HandleFunc("POST /api/webmail/install", s.requireAdmin(s.handleInstallWebmail))
	mux.HandleFunc("GET /api/adminer/status", s.requireAuth(s.handleAdminerStatus))
	mux.HandleFunc("POST /api/adminer/install", s.requireAdmin(s.handleInstallAdminer))

	// Interactive Web Terminal (WebSocket PTY)
	mux.HandleFunc("GET /api/terminal/ws", s.requireAuth(s.handleTerminalWS))

	// Serve ACME HTTP-01 challenges for the server hostname directly (works behind any reverse proxy: LSWS, OLS, Nginx)
	mux.HandleFunc("GET /.well-known/acme-challenge/{token}", s.handleHostnameACMEChallenge)

	// Embedded React SPA
	mux.Handle("/", s.spaHandler())

	return withSecurityHeaders(withCSRFProtection(mux))
}

func (s *Server) handleHostnameACMEChallenge(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" || strings.Contains(token, "..") || strings.ContainsAny(token, "/\\") {
		http.NotFound(w, r)
		return
	}
	challengeFile := filepath.Join("/var/www/_velopanel_hostname/.well-known/acme-challenge", token)
	b, err := os.ReadFile(challengeFile)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func (s *Server) spaHandler() http.Handler {
	fileServer := http.FileServer(http.FS(s.uiFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "API endpoint bulunamadi")
			return
		}
		cleanPath := strings.TrimPrefix(r.URL.Path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}
		f, err := s.uiFS.Open(cleanPath)
		if err != nil {
			// SPA fallback to index.html
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		f.Close()
		if cleanPath == "index.html" {
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		}
		fileServer.ServeHTTP(w, r)
	})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=(), payment=()")
		w.Header().Set("X-XSS-Protection", "0")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

// withCSRFProtection validates Origin/Referer headers on state-changing API requests to block cross-site CSRF.
func withCSRFProtection(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if origin := r.Header.Get("Origin"); origin != "" {
				if u, err := url.Parse(origin); err != nil || !strings.EqualFold(u.Host, r.Host) {
					writeError(w, http.StatusForbidden, "CSRF origin mismatch blocked")
					return
				}
			} else if ref := r.Header.Get("Referer"); ref != "" {
				if u, err := url.Parse(ref); err != nil || !strings.EqualFold(u.Host, r.Host) {
					writeError(w, http.StatusForbidden, "CSRF referer mismatch blocked")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4*1024*1024))
	return dec.Decode(dst)
}
