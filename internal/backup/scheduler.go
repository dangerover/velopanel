package backup

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type Progress struct {
	Running     bool   `json:"running"`
	CurrentSite string `json:"current_site,omitempty"`
	Phase       string `json:"phase,omitempty"` // "archiving", "uploading", "pruning", "stopping"
	Completed   int    `json:"completed"`
	Total       int    `json:"total"`
	StartedAt   string `json:"started_at,omitempty"`
	LiveLog     string `json:"live_log,omitempty"`
}

type Scheduler struct {
	store    *store.Store
	driver   driver.Driver
	dataDir  string
	mu       sync.Mutex
	running  bool
	stopReq  bool
	lastDay  string
	progress Progress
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

func (s *Scheduler) Progress() Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.progress
	p.Running = s.running
	return p
}

func (s *Scheduler) Stop() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return false
	}
	s.stopReq = true
	s.progress.Phase = "stopping"
	return true
}

func (s *Scheduler) isStopRequested() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopReq
}

func (s *Scheduler) updateProgress(site, phase string, completed, total int, logLines []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress.Running = s.running
	s.progress.CurrentSite = site
	if s.stopReq {
		s.progress.Phase = "stopping"
	} else {
		s.progress.Phase = phase
	}
	s.progress.Completed = completed
	s.progress.Total = total
	s.progress.LiveLog = strings.Join(logLines, "\n")
}

func quickDirSizeKB(dir string) int64 {
	if strings.TrimSpace(dir) == "" {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "du", "-sk", dir).Output()
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseInt(fields[0], 10, 64)
	return v
}

// sortSitesSmallestFirst orders sites from smallest to largest so fast sites
// finish and upload immediately without waiting behind multi-GB sites.
func sortSitesSmallestFirst(sites []store.Site) []store.Site {
	type item struct {
		site   store.Site
		sizeKB int64
	}
	list := make([]item, len(sites))
	for i, st := range sites {
		list[i] = item{site: st, sizeKB: quickDirSizeKB(st.RootDir)}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].sizeKB != list[j].sizeKB {
			return list[i].sizeKB < list[j].sizeKB
		}
		return list[i].site.Domain < list[j].site.Domain
	})
	out := make([]store.Site, len(list))
	for i, it := range list {
		out[i] = it.site
	}
	return out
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
	s.stopReq = false
	startedAt := time.Now().Format("2006-01-02 15:04:05")
	s.progress = Progress{
		Running:   true,
		StartedAt: startedAt,
	}
	s.mu.Unlock()

	var logLines []string
	hadErr := false
	remoteOK := 0
	remoteErr := 0
	var lastRemoteMsg string
	remoteEnabled := false

	defer func() {
		if r := recover(); r != nil {
			hadErr = true
			logLines = append(logLines, fmt.Sprintf("[PANIC RECOVERED] %v", r))
		}
		s.mu.Lock()
		s.running = false
		s.stopReq = false
		s.progress.Running = false
		s.progress.CurrentSite = ""
		s.progress.Phase = ""
		s.progress.LiveLog = strings.Join(logLines, "\n")
		s.mu.Unlock()
	}()

	cfg := s.store.GetBackupSchedule()
	sites := sortSitesSmallestFirst(s.store.ListSites())
	dbs := s.store.ListDatabases()
	remoteEnabled = cfg.RemoteSSH.Enabled && strings.TrimSpace(cfg.RemoteSSH.Host) != ""

	total := len(sites)
	if cfg.Scope == "full" {
		total = 1
	}
	completed := 0

	persistProgressLog := func(status string) {
		cur := s.store.GetBackupSchedule()
		cur.LastRunAt = time.Now().Format("2006-01-02 15:04:05")
		cur.LastStatus = status
		cur.LastLog = strings.Join(logLines, "\n")
		if remoteEnabled && (remoteOK > 0 || remoteErr > 0) {
			cur.RemoteSSH.LastSyncAt = cur.LastRunAt
			if remoteErr > 0 {
				cur.RemoteSSH.LastSyncStatus = "error"
			} else {
				cur.RemoteSSH.LastSyncStatus = "ok"
			}
			if lastRemoteMsg != "" {
				cur.RemoteSSH.LastSyncMessage = lastRemoteMsg
			} else {
				cur.RemoteSSH.LastSyncMessage = fmt.Sprintf("Uploaded %d backup(s)", remoteOK)
			}
		}
		_ = s.store.SetBackupSchedule(cur)
	}

	syncRemote := func(rec *store.BackupRecord, prefix, label string) {
		if !remoteEnabled {
			return
		}
		s.updateProgress(label, "uploading", completed, total, logLines)
		upRes, err := s.driver.UploadAndPruneRemoteSSHBackup(cfg.RemoteSSH, rec.FilePath, prefix)
		if err != nil {
			hadErr = true
			remoteErr++
			lastRemoteMsg = err.Error()
			logLines = append(logLines, fmt.Sprintf("  [Remote SSH ERROR] %s: %v", rec.Filename, err))
			s.updateProgress(label, "uploading", completed, total, logLines)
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
		s.updateProgress(label, "uploading", completed, total, logLines)
	}

	if cfg.Scope == "full" {
		s.updateProgress("full-server", "archiving", 0, 1, logLines)
		logLines = append(logLines, fmt.Sprintf("[1/1] Archiving full server (%d sites, %d DBs)...", len(sites), len(dbs)))
		s.updateProgress("full-server", "archiving", 0, 1, logLines)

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
			syncRemote(&rec, "velopanel-full", "full-server")
		}
		completed = 1
		s.updateProgress("full-server", "pruning", completed, total, logLines)
		persistProgressLog("running")
	} else {
		if len(sites) == 0 {
			logLines = append(logLines, "No sites found to back up.")
		}
		for idx, st := range sites {
			if s.isStopRequested() {
				logLines = append(logLines, fmt.Sprintf("[STOPPED] Cancelled by admin after %d/%d site(s).", completed, total))
				hadErr = true
				break
			}

			stepLabel := fmt.Sprintf("[%d/%d] %s", idx+1, total, st.Domain)
			logLines = append(logLines, fmt.Sprintf("%s — archiving files & DB...", stepLabel))
			s.updateProgress(st.Domain, "archiving", completed, total, logLines)

			var siteDBs []string
			for _, db := range dbs {
				if db.SiteID == st.ID {
					siteDBs = append(siteDBs, db.Name)
				}
			}
			res, err := s.driver.CreateSiteBackup(st, siteDBs, cfg.IncludeFiles, cfg.IncludeDB)
			if err != nil {
				hadErr = true
				logLines = append(logLines, fmt.Sprintf("%s FAILED: %v", stepLabel, err))
				completed++
				s.updateProgress(st.Domain, "archiving", completed, total, logLines)
				persistProgressLog("running")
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
			logLines = append(logLines, fmt.Sprintf("%s OK: %s (%d bytes)", stepLabel, res.Filename, res.SizeBytes))
			syncRemote(&rec, st.Domain, st.Domain)

			completed++
			s.updateProgress(st.Domain, "archiving", completed, total, logLines)
			persistProgressLog("running")
		}
	}

	// Enforce local retention per target (site_id or full-server)
	s.updateProgress("", "pruning", completed, total, logLines)
	retention := cfg.Retention
	if retention < 1 {
		retention = 7
	}
	pruned := s.pruneByRetention(retention)
	if pruned > 0 {
		logLines = append(logLines, fmt.Sprintf("Local retention policy (%d): pruned %d old backup(s)", retention, pruned))
	}

	finalStatus := "ok"
	if hadErr {
		finalStatus = "error"
	}
	persistProgressLog(finalStatus)
	s.store.LogActivity("backup_scheduled", cfg.Scope, finalStatus, strings.Join(logLines, "\n"))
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
