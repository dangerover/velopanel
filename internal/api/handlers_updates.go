package api

import (
	"net/http"
	"strings"
)

func (s *Server) handleUpdatesStatus(w http.ResponseWriter, r *http.Request) {
	rep, err := s.driver.GetUpdatesStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updates": rep})
}

func (s *Server) handleUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	rep, err := s.driver.CheckUpdates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("updates_check", "Sistem", "ok", "Paket ve surum guncellemeleri denetlendi")
	writeJSON(w, http.StatusOK, map[string]any{"updates": rep})
}

func (s *Server) handleUpdatesApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target string `json:"target"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	target := strings.ToLower(strings.TrimSpace(req.Target))
	if target == "" {
		target = "all"
	}
	if err := s.driver.ApplyUpdate(target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("updates_apply", target, "ok", "Guncelleme islemi baslatildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "Guncelleme arka planda baslatildi",
	})
}

func (s *Server) handleSystemReboot(w http.ResponseWriter, r *http.Request) {
	if err := s.driver.RebootSystem(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("system_reboot", "Sistem", "ok", "Sunucu yeniden baslatma komutu verildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "Sunucu yeniden baslatiliyor (yaklasik 30-60 sn icinde tekrar erisilebilir olacaktir)",
	})
}
