package api

import (
	"net/http"
	"strings"
	"time"
)

func (s *Server) handleAutoSSLStatus(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.GetAutoSSL()
	sites := s.store.ListSites()

	type siteSSLRow struct {
		ID         string `json:"id"`
		Domain     string `json:"domain"`
		SSLEnabled bool   `json:"ssl_enabled"`
		ForceHTTPS bool   `json:"force_https"`
		Issuer     string `json:"issuer"`
		ExpiresAt  string `json:"expires_at"`
		DaysLeft   int    `json:"days_left"`
	}

	rows := make([]siteSSLRow, 0, len(sites))
	sslActive := 0
	for _, st := range sites {
		exp := st.SSLExpiresAt
		issuer := st.SSLIssuer
		if st.SSLEnabled && exp == "" {
			if info, err := s.driver.CheckSSLInfo(st.Domain); err == nil && info.Enabled {
				exp = info.ExpiresAt
				issuer = info.Issuer
			}
		}
		daysLeft := -1
		if exp != "" {
			if t, err := time.Parse("2006-01-02", exp); err == nil {
				daysLeft = int(time.Until(t).Hours() / 24)
			}
		}
		if st.SSLEnabled {
			sslActive++
		}
		rows = append(rows, siteSSLRow{
			ID:         st.ID,
			Domain:     st.Domain,
			SSLEnabled: st.SSLEnabled,
			ForceHTTPS: st.ForceHTTPS,
			Issuer:     issuer,
			ExpiresAt:  exp,
			DaysLeft:   daysLeft,
		})
	}

	logOut := cfg.LastLog
	if s.autossl.IsRunning() {
		logOut = s.autossl.LiveLog()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"autossl": map[string]any{
			"enabled":         cfg.Enabled,
			"daily_hour":      cfg.DailyHour,
			"daily_minute":    cfg.DailyMinute,
			"email":           cfg.Email,
			"auto_issue_new":  cfg.AutoIssueNew,
			"force_https_new": cfg.ForceHTTPSNew,
			"last_run_at":     cfg.LastRunAt,
			"last_status":     cfg.LastStatus,
			"last_log":        logOut,
			"last_results":    cfg.LastResults,
			"next_run_at":     s.autossl.NextRunAt(cfg),
			"running":         s.autossl.IsRunning(),
			"total_sites":     len(sites),
			"ssl_active":      sslActive,
			"server_ip":       s.driver.GetServerPublicIP(),
		},
		"sites": rows,
	})
}

func (s *Server) handleUpdateAutoSSLConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled       *bool   `json:"enabled"`
		DailyHour     *int    `json:"daily_hour"`
		DailyMinute   *int    `json:"daily_minute"`
		Email         *string `json:"email"`
		AutoIssueNew  *bool   `json:"auto_issue_new"`
		ForceHTTPSNew *bool   `json:"force_https_new"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	cfg := s.store.GetAutoSSL()
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.DailyHour != nil && *req.DailyHour >= 0 && *req.DailyHour <= 23 {
		cfg.DailyHour = *req.DailyHour
	}
	if req.DailyMinute != nil && *req.DailyMinute >= 0 && *req.DailyMinute <= 59 {
		cfg.DailyMinute = *req.DailyMinute
	}
	if req.Email != nil {
		cfg.Email = strings.TrimSpace(*req.Email)
	}
	if req.AutoIssueNew != nil {
		cfg.AutoIssueNew = *req.AutoIssueNew
	}
	if req.ForceHTTPSNew != nil {
		cfg.ForceHTTPSNew = *req.ForceHTTPSNew
	}
	if err := s.store.SetAutoSSL(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.driver.EnsureAutoSSLSystemHook()
	s.store.LogActivity("autossl_config", "AutoSSL", "ok", "Gunluk AutoSSL ayarlari guncellendi")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "next_run_at": s.autossl.NextRunAt(cfg)})
}

func (s *Server) handleRunAutoSSL(w http.ResponseWriter, r *http.Request) {
	if err := s.autossl.Trigger("Manuel Calistirma"); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "AutoSSL taramasi baslatildi",
	})
}
