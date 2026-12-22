package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) handleListCrons(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Crons {
		writeError(w, http.StatusForbidden, "Cron yetkiniz yok")
		return
	}
	siteID := strings.TrimSpace(r.URL.Query().Get("site_id"))
	if !su.IsAdmin() {
		siteID = su.SiteID
	}
	jobs := s.store.ListCronJobs(siteID)
	writeJSON(w, http.StatusOK, map[string]any{"crons": jobs})
}

func (s *Server) handleCreateCron(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Crons {
		writeError(w, http.StatusForbidden, "Cron olusturma yetkiniz yok")
		return
	}
	var req struct {
		Name     string `json:"name"`
		SiteID   string `json:"site_id"`
		User     string `json:"user"`
		Schedule string `json:"schedule"`
		Command  string `json:"command"`
		Enabled  *bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	// Site users are strictly locked to their own site AND www-data (never root)
	if !su.IsAdmin() {
		req.SiteID = su.SiteID
		req.User = "www-data"
	}

	schedule := strings.TrimSpace(req.Schedule)
	command := strings.TrimSpace(req.Command)
	user := strings.TrimSpace(req.User)
	if user == "" {
		if req.SiteID != "" {
			user = "www-data"
		} else {
			user = "root"
		}
	}

	if err := driver.ValidateCronSchedule(schedule); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := driver.ValidateCronUser(user); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := driver.ValidateCronCommand(command); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	isolated := false
	siteDomain := ""
	siteID := strings.TrimSpace(req.SiteID)
	if siteID != "" {
		st, ok := s.store.GetSite(siteID)
		if !ok {
			writeError(w, http.StatusBadRequest, "Secilen site bulunamadi")
			return
		}
		siteID = st.ID
		siteDomain = st.Domain
		isolated = st.Isolated
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		if siteDomain != "" {
			name = siteDomain + " Cron"
		} else {
			name = "Sistem Cron"
		}
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	now := time.Now()
	job := store.CronJob{
		ID:         fmt.Sprintf("cron_%d", now.UnixNano()),
		Name:       name,
		SiteID:     siteID,
		SiteDomain: siteDomain,
		Isolated:   isolated,
		User:       user,
		Schedule:   schedule,
		Command:    command,
		Enabled:    enabled,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if err := s.store.UpsertCronJob(job); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncCronJobs(s.store.ListCronJobs("")); err != nil {
		_ = s.store.DeleteCronJob(job.ID)
		writeError(w, http.StatusInternalServerError, "Cron tablosu guncellenemedi: "+err.Error())
		return
	}
	s.store.LogActivity("cron_create", name, "ok", fmt.Sprintf("%s (%s)", schedule, user))
	writeJSON(w, http.StatusCreated, map[string]any{"cron": job})
}

func (s *Server) handleUpdateCron(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Crons {
		writeError(w, http.StatusForbidden, "Cron yetkiniz yok")
		return
	}
	job, ok := s.store.GetCronJob(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Cron isi bulunamadi")
		return
	}
	if !su.IsAdmin() && job.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Baska sitenin cron isini degistiremezsiniz")
		return
	}

	var req struct {
		Name     *string `json:"name"`
		SiteID   *string `json:"site_id"`
		User     *string `json:"user"`
		Schedule *string `json:"schedule"`
		Command  *string `json:"command"`
		Enabled  *bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if !su.IsAdmin() {
		www := "www-data"
		req.User = &www
		req.SiteID = nil
	}

	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		job.Name = strings.TrimSpace(*req.Name)
	}
	if req.Schedule != nil {
		sc := strings.TrimSpace(*req.Schedule)
		if err := driver.ValidateCronSchedule(sc); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		job.Schedule = sc
	}
	if req.User != nil {
		u := strings.TrimSpace(*req.User)
		if err := driver.ValidateCronUser(u); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		job.User = u
	}
	if req.Command != nil {
		cmd := strings.TrimSpace(*req.Command)
		if err := driver.ValidateCronCommand(cmd); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		job.Command = cmd
	}
	if req.SiteID != nil {
		sid := strings.TrimSpace(*req.SiteID)
		if sid == "" {
			job.SiteID = ""
			job.SiteDomain = ""
			job.Isolated = false
		} else if st, ok := s.store.GetSite(sid); ok {
			job.SiteID = st.ID
			job.SiteDomain = st.Domain
			job.Isolated = st.Isolated
		} else {
			writeError(w, http.StatusBadRequest, "Secilen site bulunamadi")
			return
		}
	}
	if req.Enabled != nil {
		job.Enabled = *req.Enabled
	}

	if err := s.store.UpsertCronJob(job); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.SyncCronJobs(s.store.ListCronJobs("")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("cron_update", job.Name, "ok", fmt.Sprintf("%s (%s)", job.Schedule, job.User))
	writeJSON(w, http.StatusOK, map[string]any{"cron": job})
}

func (s *Server) handleDeleteCron(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Crons {
		writeError(w, http.StatusForbidden, "Cron yetkiniz yok")
		return
	}
	job, ok := s.store.GetCronJob(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Cron isi bulunamadi")
		return
	}
	if !su.IsAdmin() && job.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Baska sitenin cron isini silemezsiniz")
		return
	}
	if err := s.store.DeleteCronJob(job.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.driver.SyncCronJobs(s.store.ListCronJobs(""))
	s.store.LogActivity("cron_delete", job.Name, "ok", "Cron isi silindi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRunCronNow(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Crons {
		writeError(w, http.StatusForbidden, "Cron yetkiniz yok")
		return
	}
	job, ok := s.store.GetCronJob(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Cron isi bulunamadi")
		return
	}
	if !su.IsAdmin() && (job.SiteID != su.SiteID || job.User == "root") {
		writeError(w, http.StatusForbidden, "Bu cron isini calistirma yetkiniz yok")
		return
	}
	out, err := s.driver.RunCronJobNow(job)
	job.LastRunAt = time.Now().Format("2006-01-02 15:04:05")
	if len(out) > 4000 {
		out = out[:4000] + "\n...(kisaltildi)"
	}
	job.LastOutput = out
	if err != nil {
		job.LastStatus = "error"
		_ = s.store.UpsertCronJob(job)
		s.store.LogActivity("cron_run", job.Name, "error", err.Error())
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     false,
			"output": out,
			"error":  err.Error(),
			"cron":   job,
		})
		return
	}
	job.LastStatus = "ok"
	_ = s.store.UpsertCronJob(job)
	s.store.LogActivity("cron_run", job.Name, "ok", "Manuel test calistirmasi basarili")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"output": out,
		"cron":   job,
	})
}

func (s *Server) handleGetCronLog(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Crons {
		writeError(w, http.StatusForbidden, "Cron yetkiniz yok")
		return
	}
	job, ok := s.store.GetCronJob(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Cron isi bulunamadi")
		return
	}
	if !su.IsAdmin() && job.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Bu cron loguna erisim yetkiniz yok")
		return
	}
	out, err := s.driver.GetCronJobLog(job.ID, 120)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"log": out})
}
