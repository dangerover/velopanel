package api

import (
	"fmt"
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
	w.Header().Set("Content-Type", "application/gzip")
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
	if rec.Scope != "site" {
		writeError(w, http.StatusBadRequest, "Full server archives must be extracted manually or via site backups")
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

	var req struct {
		RestoreFiles *bool `json:"restore_files"`
		RestoreDB    *bool `json:"restore_db"`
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

	out, err := s.driver.RestoreSiteBackup(rec.FilePath, site, rf, rdb)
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
