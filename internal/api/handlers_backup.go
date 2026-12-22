package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type remoteSSHPublic struct {
	Enabled         bool   `json:"enabled"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	AuthType        string `json:"auth_type"`
	HasPassword     bool   `json:"has_password"`
	HasPrivateKey   bool   `json:"has_private_key"`
	RemoteDir       string `json:"remote_dir"`
	PrunePrevious   bool   `json:"prune_previous"`
	RemoteKeep      int    `json:"remote_keep"`
	DeleteLocal     bool   `json:"delete_local"`
	LastSyncAt      string `json:"last_sync_at,omitempty"`
	LastSyncStatus  string `json:"last_sync_status,omitempty"`
	LastSyncMessage string `json:"last_sync_message,omitempty"`
}

type backupSchedulePublic struct {
	Enabled        bool            `json:"enabled"`
	Frequency      string          `json:"frequency"`
	BackupsPerWeek int             `json:"backups_per_week"`
	Weekdays       []int           `json:"weekdays"`
	Hour           int             `json:"hour"`
	Minute         int             `json:"minute"`
	Retention      int             `json:"retention"`
	Scope          string          `json:"scope"`
	IncludeFiles   bool            `json:"include_files"`
	IncludeDB      bool            `json:"include_db"`
	RemoteSSH      remoteSSHPublic `json:"remote_ssh"`
	LastRunAt      string          `json:"last_run_at,omitempty"`
	LastStatus     string          `json:"last_status,omitempty"`
	LastLog        string          `json:"last_log,omitempty"`
}

func sanitizeSchedule(cfg store.BackupScheduleConfig) backupSchedulePublic {
	return backupSchedulePublic{
		Enabled:        cfg.Enabled,
		Frequency:      cfg.Frequency,
		BackupsPerWeek: cfg.BackupsPerWeek,
		Weekdays:       cfg.Weekdays,
		Hour:           cfg.Hour,
		Minute:         cfg.Minute,
		Retention:      cfg.Retention,
		Scope:          cfg.Scope,
		IncludeFiles:   cfg.IncludeFiles,
		IncludeDB:      cfg.IncludeDB,
		RemoteSSH: remoteSSHPublic{
			Enabled:         cfg.RemoteSSH.Enabled,
			Host:            cfg.RemoteSSH.Host,
			Port:            cfg.RemoteSSH.Port,
			Username:        cfg.RemoteSSH.Username,
			AuthType:        cfg.RemoteSSH.AuthType,
			HasPassword:     strings.TrimSpace(cfg.RemoteSSH.Password) != "",
			HasPrivateKey:   strings.TrimSpace(cfg.RemoteSSH.PrivateKey) != "",
			RemoteDir:       cfg.RemoteSSH.RemoteDir,
			PrunePrevious:   cfg.RemoteSSH.PrunePrevious,
			RemoteKeep:      cfg.RemoteSSH.RemoteKeep,
			DeleteLocal:     cfg.RemoteSSH.DeleteLocal,
			LastSyncAt:      cfg.RemoteSSH.LastSyncAt,
			LastSyncStatus:  cfg.RemoteSSH.LastSyncStatus,
			LastSyncMessage: cfg.RemoteSSH.LastSyncMessage,
		},
		LastRunAt:  cfg.LastRunAt,
		LastStatus: cfg.LastStatus,
		LastLog:    cfg.LastLog,
	}
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Backups {
		writeError(w, http.StatusForbidden, "Backup permission required")
		return
	}
	siteFilter := strings.TrimSpace(r.URL.Query().Get("site_id"))
	if !su.IsAdmin() {
		siteFilter = su.SiteID
	}

	backups := s.store.ListBackups(siteFilter)
	stats, _ := s.driver.GetBackupStorageStats()

	resp := map[string]any{
		"backups": backups,
		"storage": stats,
	}
	if su.IsAdmin() {
		sched := s.store.GetBackupSchedule()
		resp["schedule"] = sanitizeSchedule(sched)
		resp["scheduler_running"] = s.backup.IsRunning()
		resp["scheduler_progress"] = s.backup.Progress()
		resp["next_run_at"] = s.backup.NextRunAt()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Backups {
		writeError(w, http.StatusForbidden, "Backup permission required")
		return
	}

	var req struct {
		Scope        string `json:"scope"` // "site" or "full"
		SiteID       string `json:"site_id"`
		IncludeFiles *bool  `json:"include_files"`
		IncludeDB    *bool  `json:"include_db"`
		Note         string `json:"note"`
		UploadRemote bool   `json:"upload_remote"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request format")
		return
	}

	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope == "" {
		scope = "site"
	}
	incFiles := true
	if req.IncludeFiles != nil {
		incFiles = *req.IncludeFiles
	}
	incDB := true
	if req.IncludeDB != nil {
		incDB = *req.IncludeDB
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > 200 {
		note = note[:200]
	}

	if scope == "full" {
		if !su.IsAdmin() {
			writeError(w, http.StatusForbidden, "Full server backup is restricted to root admin")
			return
		}
		sites := s.store.ListSites()
		dbs := s.store.ListDatabases()
		res, err := s.driver.CreateFullBackup(sites, dbs, s.cfg.DataDir)
		if err != nil {
			s.store.LogActivity("backup_create", "full-server", "error", err.Error())
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rec := store.BackupRecord{
			ID:             fmt.Sprintf("bak-%d", time.Now().UnixNano()),
			Scope:          "full",
			SiteDomain:     "full-server",
			Filename:       res.Filename,
			FilePath:       res.FilePath,
			SizeBytes:      res.SizeBytes,
			IncludesFiles:  len(sites) > 0,
			IncludesDB:     len(res.DatabaseNames) > 0,
			IncludesConfig: res.IncludesConfig,
			DatabaseNames:  res.DatabaseNames,
			Trigger:        "manual",
			Status:         "ok",
			Note:           note,
			CreatedAt:      time.Now(),
		}
		if err := s.store.AddBackup(rec); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp := map[string]any{"backup": rec}
		if req.UploadRemote {
			sched := s.store.GetBackupSchedule()
			if sched.RemoteSSH.Enabled && strings.TrimSpace(sched.RemoteSSH.Host) != "" {
				upRes, upErr := s.driver.UploadAndPruneRemoteSSHBackup(sched.RemoteSSH, rec.FilePath, "velopanel-full")
				if upErr != nil {
					resp["remote_error"] = upErr.Error()
				} else {
					resp["remote_result"] = upRes
				}
			}
		}
		s.store.LogActivity("backup_create", "full-server", "ok", fmt.Sprintf("Created full backup %s", res.Filename))
		writeJSON(w, http.StatusCreated, resp)
		return
	}

	// Site-scoped backup
	siteID := strings.TrimSpace(req.SiteID)
	if !su.IsAdmin() {
		siteID = su.SiteID
	}
	site, ok := s.store.GetSite(siteID)
	if !ok {
		writeError(w, http.StatusNotFound, "Site not found")
		return
	}

	var siteDBs []string
	if incDB {
		for _, db := range s.store.ListDatabases() {
			if db.SiteID == site.ID {
				siteDBs = append(siteDBs, db.Name)
			}
		}
	}

	res, err := s.driver.CreateSiteBackup(site, siteDBs, incFiles, incDB)
	if err != nil {
		s.store.LogActivity("backup_create", site.Domain, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	rec := store.BackupRecord{
		ID:             fmt.Sprintf("bak-%d", time.Now().UnixNano()),
		Scope:          "site",
		SiteID:         site.ID,
		SiteDomain:     site.Domain,
		Filename:       res.Filename,
		FilePath:       res.FilePath,
		SizeBytes:      res.SizeBytes,
		IncludesFiles:  incFiles,
		IncludesDB:     len(res.DatabaseNames) > 0,
		IncludesConfig: res.IncludesConfig,
		DatabaseNames:  res.DatabaseNames,
		Trigger:        "manual",
		Status:         "ok",
		Note:           note,
		CreatedAt:      time.Now(),
	}
	if err := s.store.AddBackup(rec); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := map[string]any{"backup": rec}
	if req.UploadRemote && su.IsAdmin() {
		sched := s.store.GetBackupSchedule()
		if sched.RemoteSSH.Enabled && strings.TrimSpace(sched.RemoteSSH.Host) != "" {
			upRes, upErr := s.driver.UploadAndPruneRemoteSSHBackup(sched.RemoteSSH, rec.FilePath, site.Domain)
			if upErr != nil {
				resp["remote_error"] = upErr.Error()
			} else {
				resp["remote_result"] = upRes
			}
		}
	}
	s.store.LogActivity("backup_create", site.Domain, "ok", fmt.Sprintf("Created backup %s (%d DBs)", res.Filename, len(res.DatabaseNames)))
	writeJSON(w, http.StatusCreated, resp)
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := r.PathValue("id")
	rec, ok := s.store.GetBackup(id)
	if !ok {
		writeError(w, http.StatusNotFound, "Backup not found")
		return
	}
	if !su.IsAdmin() && (!su.Permissions.Backups || rec.Scope != "site" || rec.SiteID != su.SiteID) {
		writeError(w, http.StatusForbidden, "Access denied")
		return
	}

	targetPath := rec.FilePath
	if s.driver.Mode() == "linux" {
		safe, err := driver.ResolveSafePath(driver.BackupRootDir, filepath.Base(rec.FilePath))
		if err != nil {
			writeError(w, http.StatusForbidden, "Invalid backup path")
			return
		}
		targetPath = safe
	}
	if _, err := os.Stat(targetPath); err != nil {
		writeError(w, http.StatusNotFound, "Backup file missing on disk")
		return
	}

	safeName := filepath.Base(rec.Filename)
	ct := "application/octet-stream"
	lowerName := strings.ToLower(safeName)
	switch {
	case strings.HasSuffix(lowerName, ".gz") || strings.HasSuffix(lowerName, ".tgz"):
		ct = "application/gzip"
	case strings.HasSuffix(lowerName, ".zip"):
		ct = "application/zip"
	case strings.HasSuffix(lowerName, ".sql"):
		ct = "application/sql; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	http.ServeFile(w, r, targetPath)
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := r.PathValue("id")
	rec, ok := s.store.GetBackup(id)
	if !ok {
		writeError(w, http.StatusNotFound, "Backup not found")
		return
	}

	var req struct {
		RestoreFiles *bool  `json:"restore_files"`
		RestoreDB    *bool  `json:"restore_db"`
		DBName       string `json:"db_name"`
	}
	_ = decodeJSON(r, &req)
	rf := true
	if req.RestoreFiles != nil {
		rf = *req.RestoreFiles
	}
	rdb := true
	if req.RestoreDB != nil {
		rdb = *req.RestoreDB
	}

	if rec.Scope == "full" {
		if !su.IsAdmin() {
			writeError(w, http.StatusForbidden, "Full server restore is restricted to root admin")
			return
		}
		sites := s.store.ListSites()
		out, err := s.driver.RestoreFullBackup(rec.FilePath, sites, rf, rdb)
		if err != nil {
			s.store.LogActivity("backup_restore", "full-server", "error", err.Error())
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.store.LogActivity("backup_restore", "full-server", "ok", fmt.Sprintf("Restored full backup %s (files=%v, db=%v)", rec.Filename, rf, rdb))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "log": out})
		return
	}

	if !su.IsAdmin() && (!su.Permissions.Backups || rec.SiteID != su.SiteID) {
		writeError(w, http.StatusForbidden, "Access denied")
		return
	}
	site, ok := s.store.GetSite(rec.SiteID)
	if !ok {
		writeError(w, http.StatusNotFound, "Target site no longer exists")
		return
	}

	lowerFn := strings.ToLower(rec.Filename)
	var (
		out string
		err error
	)
	if strings.HasSuffix(lowerFn, ".zip") || strings.HasSuffix(lowerFn, ".sql") || strings.HasSuffix(lowerFn, ".sql.gz") {
		dbName := strings.TrimSpace(req.DBName)
		if dbName == "" && len(rec.DatabaseNames) > 0 {
			dbName = rec.DatabaseNames[0]
		}
		if dbName == "" && (strings.HasSuffix(lowerFn, ".sql") || strings.HasSuffix(lowerFn, ".sql.gz")) {
			for _, db := range s.store.ListDatabases() {
				if db.SiteID == site.ID {
					dbName = db.Name
					break
				}
			}
		}
		out, err = s.driver.RestoreUploadedFile(rec.FilePath, rec.Filename, site, dbName, rf, rdb)
	} else {
		out, err = s.driver.RestoreSiteBackup(rec.FilePath, site, rf, rdb)
	}
	if err != nil {
		s.store.LogActivity("backup_restore", site.Domain, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("backup_restore", site.Domain, "ok", fmt.Sprintf("Restored %s (files=%v, db=%v)", rec.Filename, rf, rdb))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "log": out})
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	id := r.PathValue("id")
	rec, ok := s.store.GetBackup(id)
	if !ok {
		writeError(w, http.StatusNotFound, "Backup not found")
		return
	}
	if !su.IsAdmin() && (!su.Permissions.Backups || rec.Scope != "site" || rec.SiteID != su.SiteID) {
		writeError(w, http.StatusForbidden, "Access denied")
		return
	}
	if err := s.driver.DeleteBackupFile(rec.FilePath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.DeleteBackup(rec.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("backup_delete", rec.SiteDomain, "ok", "Deleted backup "+rec.Filename)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUpdateBackupSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled        *bool  `json:"enabled"`
		Frequency      string `json:"frequency"`
		BackupsPerWeek *int   `json:"backups_per_week"`
		Weekdays       []int  `json:"weekdays"`
		Hour           *int   `json:"hour"`
		Minute         *int   `json:"minute"`
		Retention      *int   `json:"retention"`
		Scope          string `json:"scope"`
		IncludeFiles   *bool  `json:"include_files"`
		IncludeDB      *bool  `json:"include_db"`
		RemoteSSH      *struct {
			Enabled       *bool  `json:"enabled"`
			Host          string `json:"host"`
			Port          *int   `json:"port"`
			Username      string `json:"username"`
			AuthType      string `json:"auth_type"`
			Password      string `json:"password"`
			PrivateKey    string `json:"private_key"`
			RemoteDir     string `json:"remote_dir"`
			PrunePrevious *bool  `json:"prune_previous"`
			RemoteKeep    *int   `json:"remote_keep"`
			DeleteLocal   *bool  `json:"delete_local"`
		} `json:"remote_ssh"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	cfg := s.store.GetBackupSchedule()
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.BackupsPerWeek != nil && *req.BackupsPerWeek >= 1 && *req.BackupsPerWeek <= 7 {
		cfg.BackupsPerWeek = *req.BackupsPerWeek
		if len(req.Weekdays) == 0 {
			cfg.Weekdays = store.DefaultWeekdaysForCount(cfg.BackupsPerWeek)
		}
		if cfg.BackupsPerWeek == 7 {
			cfg.Frequency = "daily"
		} else {
			cfg.Frequency = "weekly"
		}
	} else if req.Frequency == "daily" || req.Frequency == "weekly" {
		cfg.Frequency = req.Frequency
	}
	if len(req.Weekdays) > 0 {
		seen := make(map[int]bool)
		var clean []int
		for _, d := range req.Weekdays {
			if d >= 0 && d <= 6 && !seen[d] {
				seen[d] = true
				clean = append(clean, d)
			}
		}
		if len(clean) > 0 {
			cfg.Weekdays = clean
			cfg.BackupsPerWeek = len(clean)
			if len(clean) == 7 {
				cfg.Frequency = "daily"
			} else {
				cfg.Frequency = "weekly"
			}
		}
	}
	if req.Hour != nil && *req.Hour >= 0 && *req.Hour <= 23 {
		cfg.Hour = *req.Hour
	}
	if req.Minute != nil && *req.Minute >= 0 && *req.Minute <= 59 {
		cfg.Minute = *req.Minute
	}
	if req.Retention != nil && *req.Retention >= 1 && *req.Retention <= 60 {
		cfg.Retention = *req.Retention
	}
	if req.Scope == "sites" || req.Scope == "full" {
		cfg.Scope = req.Scope
	}
	if req.IncludeFiles != nil {
		cfg.IncludeFiles = *req.IncludeFiles
	}
	if req.IncludeDB != nil {
		cfg.IncludeDB = *req.IncludeDB
	}
	if req.RemoteSSH != nil {
		rs := req.RemoteSSH
		if rs.Enabled != nil {
			cfg.RemoteSSH.Enabled = *rs.Enabled
		}
		cfg.RemoteSSH.Host = strings.TrimSpace(rs.Host)
		if rs.Port != nil && *rs.Port >= 1 && *rs.Port <= 65535 {
			cfg.RemoteSSH.Port = *rs.Port
		}
		cfg.RemoteSSH.Username = strings.TrimSpace(rs.Username)
		if rs.AuthType == "password" || rs.AuthType == "key" {
			cfg.RemoteSSH.AuthType = rs.AuthType
		}
		// Keep existing stored password/key if user left input blank when editing other fields
		if rs.Password != "" {
			cfg.RemoteSSH.Password = rs.Password
		}
		if strings.TrimSpace(rs.PrivateKey) != "" {
			cfg.RemoteSSH.PrivateKey = rs.PrivateKey
		}
		if strings.TrimSpace(rs.RemoteDir) != "" {
			cfg.RemoteSSH.RemoteDir = strings.TrimSpace(rs.RemoteDir)
		}
		if rs.PrunePrevious != nil {
			cfg.RemoteSSH.PrunePrevious = *rs.PrunePrevious
		}
		if rs.RemoteKeep != nil && *rs.RemoteKeep >= 1 && *rs.RemoteKeep <= 30 {
			cfg.RemoteSSH.RemoteKeep = *rs.RemoteKeep
		}
		if rs.DeleteLocal != nil {
			cfg.RemoteSSH.DeleteLocal = *rs.DeleteLocal
		}
	}
	if err := s.store.SetBackupSchedule(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("backup_schedule", cfg.Scope, "ok", fmt.Sprintf("enabled=%v %dx/week %02d:%02d keep=%d remote_ssh=%v", cfg.Enabled, cfg.BackupsPerWeek, cfg.Hour, cfg.Minute, cfg.Retention, cfg.RemoteSSH.Enabled))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"schedule":    sanitizeSchedule(cfg),
		"next_run_at": s.backup.NextRunAt(),
	})
}

func (s *Server) handleTestRemoteSSHBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host       string `json:"host"`
		Port       int    `json:"port"`
		Username   string `json:"username"`
		AuthType   string `json:"auth_type"`
		Password   string `json:"password"`
		PrivateKey string `json:"private_key"`
		RemoteDir  string `json:"remote_dir"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	stored := s.store.GetBackupSchedule().RemoteSSH
	testCfg := store.RemoteSSHBackupConfig{
		Enabled:    true,
		Host:       strings.TrimSpace(req.Host),
		Port:       req.Port,
		Username:   strings.TrimSpace(req.Username),
		AuthType:   strings.TrimSpace(req.AuthType),
		Password:   req.Password,
		PrivateKey: req.PrivateKey,
		RemoteDir:  strings.TrimSpace(req.RemoteDir),
	}
	if testCfg.Host == "" {
		testCfg.Host = stored.Host
	}
	if testCfg.Port <= 0 {
		testCfg.Port = stored.Port
	}
	if testCfg.Username == "" {
		testCfg.Username = stored.Username
	}
	if testCfg.AuthType == "" {
		testCfg.AuthType = stored.AuthType
	}
	if testCfg.Password == "" {
		testCfg.Password = stored.Password
	}
	if strings.TrimSpace(testCfg.PrivateKey) == "" {
		testCfg.PrivateKey = stored.PrivateKey
	}
	if testCfg.RemoteDir == "" {
		testCfg.RemoteDir = stored.RemoteDir
	}

	res, err := s.driver.TestRemoteSSHBackup(testCfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

func (s *Server) handleRunScheduledBackup(w http.ResponseWriter, r *http.Request) {
	if s.backup.IsRunning() {
		writeError(w, http.StatusConflict, "A scheduled backup run is already in progress")
		return
	}
	go s.backup.RunNow()
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "Scheduled backup job started in background",
	})
}

func (s *Server) handleStopScheduledBackup(w http.ResponseWriter, r *http.Request) {
	stopped := s.backup.Stop()
	if !stopped {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"message": "No scheduled backup job is currently running",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Stop requested; backup job will stop cleanly after current step",
	})
}

func (s *Server) handleUploadAndRestoreBackup(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Backups {
		writeError(w, http.StatusForbidden, "Backup restore permission required")
		return
	}

	// Allow up to 4GB backup archive uploads (streamed to disk via temp files beyond 32MB)
	r.Body = http.MaxBytesReader(w, r.Body, 4<<30)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "Failed to read uploaded backup file: "+err.Error())
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Backup file is required")
		return
	}
	defer file.Close()

	origName := filepath.Base(strings.TrimSpace(header.Filename))
	lower := strings.ToLower(origName)
	if !strings.HasSuffix(lower, ".tar.gz") && !strings.HasSuffix(lower, ".tgz") &&
		!strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".sql") && !strings.HasSuffix(lower, ".sql.gz") {
		writeError(w, http.StatusBadRequest, "Unsupported file format (supported: .tar.gz, .tgz, .zip, .sql, .sql.gz)")
		return
	}

	scope := strings.ToLower(strings.TrimSpace(r.FormValue("scope")))
	if scope == "" {
		scope = "site"
	}
	if scope == "full" && !su.IsAdmin() {
		writeError(w, http.StatusForbidden, "Full server restore is restricted to root admin")
		return
	}

	rf := strings.ToLower(strings.TrimSpace(r.FormValue("restore_files"))) != "false"
	rdb := strings.ToLower(strings.TrimSpace(r.FormValue("restore_db"))) != "false"
	uploadOnly := strings.ToLower(strings.TrimSpace(r.FormValue("upload_only"))) == "true"
	keepArchive := uploadOnly || strings.ToLower(strings.TrimSpace(r.FormValue("keep_archive"))) == "true"
	dbName := strings.TrimSpace(r.FormValue("db_name"))

	var targetSite store.Site
	if scope == "site" {
		siteID := strings.TrimSpace(r.FormValue("site_id"))
		if !su.IsAdmin() {
			siteID = su.SiteID
		}
		st, ok := s.store.GetSite(siteID)
		if !ok {
			writeError(w, http.StatusNotFound, "Target site not found")
			return
		}
		targetSite = st
		// If restoring a .sql/.sql.gz and no db_name was provided, auto-pick first linked DB for this site
		if (strings.HasSuffix(lower, ".sql") || strings.HasSuffix(lower, ".sql.gz")) && dbName == "" {
			for _, db := range s.store.ListDatabases() {
				if db.SiteID == targetSite.ID {
					dbName = db.Name
					break
				}
			}
		}
		// Enforce site ownership on SQL restore for non-admins
		if !su.IsAdmin() && dbName != "" {
			owned := false
			for _, db := range s.store.ListDatabases() {
				if db.SiteID == su.SiteID && db.Name == dbName {
					owned = true
					break
				}
			}
			if !owned {
				writeError(w, http.StatusForbidden, "Selected database does not belong to your site")
				return
			}
		}
	}

	// Save uploaded file safely into backup dir (linux) or temp dir (mock)
	destDir := driver.BackupRootDir
	if s.driver.Mode() != "linux" {
		destDir = filepath.Join(os.TempDir(), "velopanel-mock-backups")
	}
	_ = os.MkdirAll(destDir, 0700)

	safeBase := strings.Map(func(c rune) rune {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			return c
		}
		return '_'
	}, origName)
	storedName := fmt.Sprintf("upload_%d_%s", time.Now().Unix(), safeBase)
	savedPath := filepath.Join(destDir, storedName)

	dst, err := os.OpenFile(savedPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save uploaded backup: "+err.Error())
		return
	}
	written, copyErr := io.Copy(dst, file)
	dst.Close()
	if copyErr != nil {
		_ = os.Remove(savedPath)
		writeError(w, http.StatusInternalServerError, "Upload stream error: "+copyErr.Error())
		return
	}

	isSQL := strings.HasSuffix(lower, ".sql") || strings.HasSuffix(lower, ".sql.gz")
	isZip := strings.HasSuffix(lower, ".zip")
	if !keepArchive {
		defer os.Remove(savedPath)
	}

	makeRecord := func() store.BackupRecord {
		rec := store.BackupRecord{
			ID:             fmt.Sprintf("bak-%d", time.Now().UnixNano()),
			Scope:          scope,
			SiteID:         targetSite.ID,
			SiteDomain:     targetSite.Domain,
			Filename:       storedName,
			FilePath:       savedPath,
			SizeBytes:      written,
			IncludesFiles:  !isSQL && (isZip || rf),
			IncludesDB:     isSQL || (!isZip && rdb),
			IncludesConfig: false,
			Trigger:        "manual",
			Status:         "ok",
			Note:           "Uploaded: " + origName,
			CreatedAt:      time.Now(),
		}
		if dbName != "" {
			rec.DatabaseNames = []string{dbName}
		}
		if scope == "full" {
			rec.SiteDomain = "full-server"
		}
		return rec
	}

	if uploadOnly {
		rec := makeRecord()
		if err := s.store.AddBackup(rec); err != nil {
			_ = os.Remove(savedPath)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		targetLabel := targetSite.Domain
		if scope == "full" {
			targetLabel = "full-server"
		}
		s.store.LogActivity("backup_upload", targetLabel, "ok", fmt.Sprintf("Uploaded backup archive %s (%d bytes)", origName, written))
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok":     true,
			"backup": rec,
			"log":    fmt.Sprintf("Uploaded %s (%d bytes) to backup archives for %s.", origName, written, targetLabel),
		})
		return
	}

	var restoreLog string
	if scope == "full" {
		restoreLog, err = s.driver.RestoreFullBackup(savedPath, s.store.ListSites(), rf, rdb)
	} else {
		restoreLog, err = s.driver.RestoreUploadedFile(savedPath, origName, targetSite, dbName, rf, rdb)
	}
	if err != nil {
		targetLabel := targetSite.Domain
		if scope == "full" {
			targetLabel = "full-server"
		}
		s.store.LogActivity("backup_upload_restore", targetLabel, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if keepArchive {
		_ = s.store.AddBackup(makeRecord())
	}

	targetLabel := targetSite.Domain
	if scope == "full" {
		targetLabel = "full-server"
	}
	s.store.LogActivity("backup_upload_restore", targetLabel, "ok", fmt.Sprintf("Uploaded & restored %s", origName))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "log": restoreLog})
}

func (s *Server) handleListRemoteSSHBackups(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.GetBackupSchedule().RemoteSSH
	if strings.TrimSpace(cfg.Host) == "" {
		writeError(w, http.StatusBadRequest, "Remote SSH backup server is not configured yet")
		return
	}
	files, err := s.driver.ListRemoteSSHBackups(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"files":      files,
		"host":       cfg.Host,
		"remote_dir": cfg.RemoteDir,
	})
}

func (s *Server) handleRestoreRemoteSSHBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Filename     string `json:"filename"`
		Action       string `json:"action"` // "restore" or "pull"
		Scope        string `json:"scope"`  // "site" or "full"
		SiteID       string `json:"site_id"`
		RestoreFiles *bool  `json:"restore_files"`
		RestoreDB    *bool  `json:"restore_db"`
		KeepLocal    *bool  `json:"keep_local"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request format")
		return
	}
	filename := filepath.Base(strings.TrimSpace(req.Filename))
	if filename == "" {
		writeError(w, http.StatusBadRequest, "Remote filename is required")
		return
	}

	cfg := s.store.GetBackupSchedule().RemoteSSH
	if strings.TrimSpace(cfg.Host) == "" {
		writeError(w, http.StatusBadRequest, "Remote SSH backup server is not configured")
		return
	}

	localPath, sizeBytes, err := s.driver.DownloadRemoteSSHBackup(cfg, filename)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope == "" {
		if strings.HasPrefix(filename, "velopanel-full") {
			scope = "full"
		} else {
			scope = "site"
		}
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "restore"
	}
	keepLocal := true
	if req.KeepLocal != nil {
		keepLocal = *req.KeepLocal
	}

	var targetSite store.Site
	if scope == "site" {
		if st, ok := s.store.GetSite(strings.TrimSpace(req.SiteID)); ok {
			targetSite = st
		} else {
			// Try auto-matching domain prefix from filename (<domain>_YYYYMMDD-HHMMSS.tar.gz)
			for _, st := range s.store.ListSites() {
				if strings.HasPrefix(filename, st.Domain+"_") {
					targetSite = st
					break
				}
			}
		}
		if action == "restore" && targetSite.ID == "" {
			if !keepLocal {
				_ = s.driver.DeleteBackupFile(localPath)
			}
			writeError(w, http.StatusBadRequest, "Please select a target site to restore this backup into")
			return
		}
	}

	if action == "pull" || keepLocal {
		// Register in local backup archive table if not already present
		exists := false
		for _, b := range s.store.ListBackups("") {
			if b.Filename == filename {
				exists = true
				break
			}
		}
		if !exists {
			dom := targetSite.Domain
			if scope == "full" || dom == "" {
				dom = "full-server"
				if scope == "site" {
					dom = strings.SplitN(filename, "_", 2)[0]
				}
			}
			_ = s.store.AddBackup(store.BackupRecord{
				ID:             fmt.Sprintf("bak-%d", time.Now().UnixNano()),
				Scope:          scope,
				SiteID:         targetSite.ID,
				SiteDomain:     dom,
				Filename:       filename,
				FilePath:       localPath,
				SizeBytes:      sizeBytes,
				IncludesFiles:  true,
				IncludesDB:     true,
				IncludesConfig: true,
				Trigger:        "manual",
				Status:         "ok",
				Note:           "Pulled from Remote SSH (" + cfg.Host + ")",
				CreatedAt:      time.Now(),
			})
		}
	}

	if action == "pull" {
		s.store.LogActivity("backup_remote_pull", filename, "ok", fmt.Sprintf("Downloaded %s from %s", filename, cfg.Host))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":  true,
			"log": fmt.Sprintf("Downloaded %s (%d bytes) from %s into local backups.", filename, sizeBytes, cfg.Host),
		})
		return
	}

	rf := true
	if req.RestoreFiles != nil {
		rf = *req.RestoreFiles
	}
	rdb := true
	if req.RestoreDB != nil {
		rdb = *req.RestoreDB
	}

	var restoreLog string
	if scope == "full" {
		restoreLog, err = s.driver.RestoreFullBackup(localPath, s.store.ListSites(), rf, rdb)
	} else {
		restoreLog, err = s.driver.RestoreSiteBackup(localPath, targetSite, rf, rdb)
	}
	if !keepLocal {
		_ = s.driver.DeleteBackupFile(localPath)
	}
	if err != nil {
		s.store.LogActivity("backup_remote_restore", filename, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("backup_remote_restore", filename, "ok", fmt.Sprintf("Pulled & restored %s from %s", filename, cfg.Host))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "log": restoreLog})
}
