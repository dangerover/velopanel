package api

import (
	"net/http"
	"strings"
)

func (s *Server) handleCacheStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.driver.GetCacheStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cache": st})
}

func (s *Server) handleCacheInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Service string `json:"service"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	svc := strings.ToLower(strings.TrimSpace(req.Service))
	if err := s.driver.InstallCacheService(svc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("cache_install", svc, "ok", svc+" kurulumu baslatildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": svc + " kurulumu arka planda baslatildi",
	})
}

func (s *Server) handleCacheControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Service string `json:"service"`
		Action  string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	svc := strings.ToLower(strings.TrimSpace(req.Service))
	act := strings.ToLower(strings.TrimSpace(req.Action))
	if err := s.driver.ControlCacheService(svc, act); err != nil {
		s.store.LogActivity("cache_control", svc, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("cache_control", svc, "ok", svc+" -> "+act)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCacheConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Service     string `json:"service"`
		MaxMemoryMB int    `json:"max_memory_mb"`
		Password    string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	svc := strings.ToLower(strings.TrimSpace(req.Service))
	if err := s.driver.UpdateCacheConfig(svc, req.MaxMemoryMB, req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("cache_config", svc, "ok", "Bellek/yapilandirma guncellendi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
