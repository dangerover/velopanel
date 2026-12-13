package backup

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type Scheduler struct {
	store   *store.Store
	driver  driver.Driver
	dataDir string
	mu      sync.Mutex
	running bool
	lastDay string
}

func New(st *store.Store, drv driver.Driver, dataDir string) *Scheduler {
	return &Scheduler{
		store:   st,
		driver:  drv,
		dataDir: dataDir,
	}
}

func (s *Scheduler) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func effectiveWeekdays(cfg store.BackupScheduleConfig) map[time.Weekday]bool {
	days := make(map[time.Weekday]bool)
	src := cfg.Weekdays
	if len(src) == 0 {
		count := cfg.BackupsPerWeek
		if count < 1 || count > 7 {
			if cfg.Frequency == "weekly" {
				count = 1
			} else {
				count = 7
			}
		}
		src = store.DefaultWeekdaysForCount(count)
	}
	for _, d := range src {
		if d >= 0 && d <= 6 {
			days[time.Weekday(d)] = true
		}
	}
	if len(days) == 0 {
		days[time.Sunday] = true
	}
	return days
}

func (s *Scheduler) NextRunAt() string {
	cfg := s.store.GetBackupSchedule()
	if !cfg.Enabled {
		return ""
	}
	now := time.Now()
	allowed := effectiveWeekdays(cfg)
	for offset := 0; offset <= 7; offset++ {
		day := now.AddDate(0, 0, offset)
		if !allowed[day.Weekday()] {
			continue
		}
		cand := time.Date(day.Year(), day.Month(), day.Day(), cfg.Hour, cfg.Minute, 0, 0, now.Location())
		if cand.After(now) {
			return cand.Format("2006-01-02 15:04 (Mon)")
		}
	}
	return ""
}

func (s *Scheduler) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(45 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				cfg := s.store.GetBackupSchedule()
				if !cfg.Enabled {
					continue
				}
				allowed := effectiveWeekdays(cfg)
				if !allowed[now.Weekday()] {
					continue
				}
				dayKey := now.Format("2006-01-02")
				if now.Hour() == cfg.Hour && now.Minute() == cfg.Minute {
					s.mu.Lock()
					already := s.lastDay == dayKey
					if !already {
						s.lastDay = dayKey
					}
					s.mu.Unlock()
					if !already {
						go s.RunNow()
					}
				}
			}
		}
	}()
}

func (s *Scheduler) RunNow() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	cfg := s.store.GetBackupSchedule()
	sites := s.store.ListSites()
	dbs := s.store.ListDatabases()
	var logLines []string
	hadErr := false
	remoteEnabled := cfg.RemoteSSH.Enabled && strings.TrimSpace(cfg.RemoteSSH.Host) != ""
	remoteOK := 0
	remoteErr := 0
	var lastRemoteMsg string

	syncRemote := func(rec *store.BackupRecord, prefix string) {
		if !remoteEnabled {
			return
		}
		upRes, err := s.driver.UploadAndPruneRemoteSSHBackup(cfg.RemoteSSH, rec.FilePath, prefix)
		if err != nil {
			hadErr = true
			remoteErr++
			lastRemoteMsg = err.Error()
			logLines = append(logLines, fmt.Sprintf("  [Remote SSH ERROR] %s: %v", rec.Filename, err))
			return
		}
		remoteOK++
		lastRemoteMsg = upRes.Message
		logLines = append(logLines, fmt.Sprintf("  [Remote SSH OK] %s", upRes.Message))
		if cfg.RemoteSSH.DeleteLocal {
			_ = s.driver.DeleteBackupFile(rec.FilePath)
			_ = s.store.DeleteBackup(rec.ID)
			logLines = append(logLines, fmt.Sprintf("  [Local Cleanup] Removed local copy %s after verified remote upload", rec.Filename))
		}
	}

	if cfg.Scope == "full" {
		res, err := s.driver.CreateFullBackup(sites, dbs, s.dataDir)
		if err != nil {
			hadErr = true
			logLines = append(logLines, "Full backup failed: "+err.Error())
		} else {
			rec := store.BackupRecord{
				ID:             fmt.Sprintf("bak-%d", time.Now().UnixNano()),
				Scope:          "full",
				SiteDomain:     "full-server",
				Filename:       res.Filename,
				FilePath:       res.FilePath,
				SizeBytes:      res.SizeBytes,
				IncludesFiles:  len(sites) > 0,
				IncludesDB:     len(res.DatabaseNames) > 0,
				IncludesConfig: true,
				DatabaseNames:  res.DatabaseNames,
				Trigger:        "scheduled",
				Status:         "ok",
				Note:           "Scheduled full backup",
				CreatedAt:      time.Now(),
			}
			_ = s.store.AddBackup(rec)
			logLines = append(logLines, fmt.Sprintf("Full backup OK: %s (%d bytes)", res.Filename, res.SizeBytes))
			syncRemote(&rec, "velopanel-full")
		}
	} else {
		for _, st := range sites {
			var siteDBs []string
			for _, db := range dbs {
				if db.SiteID == st.ID {
					siteDBs = append(siteDBs, db.Name)
				}
			}
			res, err := s.driver.CreateSiteBackup(st, siteDBs, cfg.IncludeFiles, cfg.IncludeDB)
			if err != nil {
				hadErr = true
				logLines = append(logLines, fmt.Sprintf("%s failed: %v", st.Domain, err))
				continue
			}
			rec := store.BackupRecord{
				ID:             fmt.Sprintf("bak-%d", time.Now().UnixNano()),
				Scope:          "site",
				SiteID:         st.ID,
				SiteDomain:     st.Domain,
				Filename:       res.Filename,
				FilePath:       res.FilePath,
				SizeBytes:      res.SizeBytes,
				IncludesFiles:  cfg.IncludeFiles,
				IncludesDB:     len(res.DatabaseNames) > 0,
				IncludesConfig: res.IncludesConfig,
				DatabaseNames:  res.DatabaseNames,
				Trigger:        "scheduled",
				Status:         "ok",
				Note:           "Scheduled backup",
				CreatedAt:      time.Now(),
			}
			_ = s.store.AddBackup(rec)
			logLines = append(logLines, fmt.Sprintf("%s OK: %s (%d bytes)", st.Domain, res.Filename, res.SizeBytes))
			syncRemote(&rec, st.Domain)
		}
	}

	// Enforce local retention per target (site_id or full-server)
	retention := cfg.Retention
	if retention < 1 {
		retention = 7
	}
	pruned := s.pruneByRetention(retention)
	if pruned > 0 {
		logLines = append(logLines, fmt.Sprintf("Local retention policy (%d): pruned %d old backup(s)", retention, pruned))
	}

	nowStr := time.Now().Format("2006-01-02 15:04:05")
	cfg = s.store.GetBackupSchedule() // reload latest user edits before saving status
	cfg.LastRunAt = nowStr
	if hadErr {
		cfg.LastStatus = "error"
	} else {
		cfg.LastStatus = "ok"
	}
	cfg.LastLog = strings.Join(logLines, "\n")
	if remoteEnabled {
		cfg.RemoteSSH.LastSyncAt = nowStr
		if remoteErr > 0 {
			cfg.RemoteSSH.LastSyncStatus = "error"
		} else {
			cfg.RemoteSSH.LastSyncStatus = "ok"
		}
		if lastRemoteMsg != "" {
			cfg.RemoteSSH.LastSyncMessage = lastRemoteMsg
		} else {
			cfg.RemoteSSH.LastSyncMessage = fmt.Sprintf("Uploaded %d backup(s)", remoteOK)
		}
	}
	_ = s.store.SetBackupSchedule(cfg)
	s.store.LogActivity("backup_scheduled", cfg.Scope, cfg.LastStatus, cfg.LastLog)
}

func (s *Scheduler) pruneByRetention(keep int) int {
	all := s.store.ListBackups("")
	counts := make(map[string]int)
	pruned := 0
	for _, b := range all {
		key := b.Scope + ":" + b.SiteDomain
		counts[key]++
		if counts[key] > keep {
			_ = s.driver.DeleteBackupFile(b.FilePath)
			_ = s.store.DeleteBackup(b.ID)
			pruned++
		}
	}
	return pruned
}
