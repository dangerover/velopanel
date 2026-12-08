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
		resp["schedule"] = sched
		resp["scheduler_running"] = s.backup.IsRunning()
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
		s.store.LogActivity("backup_create", "full-server", "ok", fmt.Sprintf("Created full backup %s", res.Filename))
		writeJSON(w, http.StatusCreated, map[string]any{"backup": rec})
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
	s.store.LogActivity("backup_create", site.Domain, "ok", fmt.Sprintf("Created backup %s (%d DBs)", res.Filename, len(res.DatabaseNames)))
	writeJSON(w, http.StatusCreated, map[string]any{"backup": rec})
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
		Enabled      *bool  `json:"enabled"`
		Frequency    string `json:"frequency"`
		Hour         *int   `json:"hour"`
		Minute       *int   `json:"minute"`
		Retention    *int   `json:"retention"`
		Scope        string `json:"scope"`
		IncludeFiles *bool  `json:"include_files"`
		IncludeDB    *bool  `json:"include_db"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	cfg := s.store.GetBackupSchedule()
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.Frequency == "daily" || req.Frequency == "weekly" {
		cfg.Frequency = req.Frequency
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
	if err := s.store.SetBackupSchedule(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("backup_schedule", cfg.Scope, "ok", fmt.Sprintf("enabled=%v %s %02d:%02d keep=%d", cfg.Enabled, cfg.Frequency, cfg.Hour, cfg.Minute, cfg.Retention))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"schedule":    cfg,
		"next_run_at": s.backup.NextRunAt(),
	})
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
