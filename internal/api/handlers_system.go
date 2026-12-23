package api

import (
	"net/http"
	"strings"

	"velopanel/internal/auth"
)

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	m, err := s.driver.GetMetrics()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sites := s.store.ListSites()
	dbs := s.store.ListDatabases()
	sslCount := 0
	for _, st := range sites {
		if st.SSLEnabled {
			sslCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metrics": m,
		"summary": map[string]int{
			"sites":     len(sites),
			"ssl_sites": sslCount,
			"databases": len(dbs),
		},
	})
}

func (s *Server) handleRestartService(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "nginx" || name == "lsws" || name == "openlitespeed" {
		if !s.webMu.TryLock() {
			writeError(w, http.StatusConflict, "Another web server operation is in progress")
			return
		}
		defer s.webMu.Unlock()
		}
	if err := s.driver.RestartService(name); err != nil {
		s.store.LogActivity("service_restart", name, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("service_restart", name, "ok", "Servis yeniden baslatildi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleActivities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"activities": s.store.ListActivities(25),
	})
}

func (s *Server) handleLiveMonitor(w http.ResponseWriter, r *http.Request) {
	rep, err := s.driver.GetLiveMonitor()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitor": rep})
}

func (s *Server) handleSystemPower(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "reboot":
		if err := s.driver.RebootSystem(); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.store.LogActivity("system_reboot", "Sistem", "ok", "Sunucu yeniden baslatma komutu verildi")
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":      true,
			"action":  "reboot",
			"message": "Sunucu yeniden baslatiliyor (yaklasik 30-60 sn icinde tekrar erisilebilir olacaktir)",
		})
	case "shutdown":
		if err := s.driver.ShutdownSystem(); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.store.LogActivity("system_shutdown", "Sistem", "ok", "Sunucu kapatma (poweroff) komutu verildi")
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":      true,
			"action":  "shutdown",
			"message": "Sunucu kapatiliyor (tekrar acmak icin VPS saglayici panelini kullanin)",
		})
	default:
		writeError(w, http.StatusBadRequest, "Gecersiz guc islemi (reboot veya shutdown)")
	}
}

func (s *Server) handleChangeRootPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPanelPassword string `json:"current_panel_password"`
		NewRootPassword      string `json:"new_root_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	admin := s.store.GetAdmin()
	if s.driver.Mode() == "linux" {
		if !s.driver.VerifySystemRootPassword(req.CurrentPanelPassword) {
			writeError(w, http.StatusBadRequest, "Mevcut Linux root sifresi hatali")
			return
		}
	} else if !auth.CheckPassword(admin.PasswordHash, req.CurrentPanelPassword) {
		writeError(w, http.StatusBadRequest, "Mevcut yonetici sifresi hatali")
		return
	}
	if len(req.NewRootPassword) < 8 || len(req.NewRootPassword) > 128 {
		writeError(w, http.StatusBadRequest, "Yeni root sifresi 8 ile 128 karakter arasinda olmalidir")
		return
	}
	if err := s.driver.ChangeSystemRootPassword(req.NewRootPassword); err != nil {
		s.store.LogActivity("root_password_change", "root", "error", "Linux root sifresi degistirilemedi")
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.driver.Mode() == "linux" {
		_ = s.store.SetAdmin(admin.Username, admin.PasswordHash)
		s.issue(w, r, getSession(r).Username, "admin", "")
	}
	s.store.LogActivity("root_password_change", "root", "ok", "Linux sunucu root sifresi basariyla degistirildi")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Linux sunucu root sifresi basariyla degistirildi!",
	})
}
