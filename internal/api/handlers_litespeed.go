package api

import (
	"net/http"
	"strings"
)

func (s *Server) handleLiteSpeedStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.driver.GetLiteSpeedStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ols, _ := s.driver.GetOpenLiteSpeedStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"litespeed":     st,
		"openlitespeed": ols,
	})
}

func (s *Server) handleOpenLiteSpeedInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AdminPassword string `json:"admin_password"`
		InstallLSPHP  bool   `json:"install_lsphp"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if err := s.driver.InstallOpenLiteSpeed(req.AdminPassword, req.InstallLSPHP); err != nil {
		s.store.LogActivity("ols_install", "OpenLiteSpeed", "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("ols_install", "OpenLiteSpeed", "ok", "OpenLiteSpeed kurulumu baslatildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "OpenLiteSpeed kurulumu arka planda baslatildi",
	})
}

func (s *Server) handleOpenLiteSpeedControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if !s.webMu.TryLock() {
		writeError(w, http.StatusConflict, "Another web server operation is in progress")
		return
	}
	defer s.webMu.Unlock()
	if req.Action != "stop" && s.driver.GetActiveEngine() != "openlitespeed" {
		writeError(w, http.StatusConflict, "Select this web server before starting it")
		return
	}
	if err := s.driver.ControlOpenLiteSpeed(req.Action); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("ols_"+req.Action, "openlitespeed", "ok", "OpenLiteSpeed servis islemi tamamlandi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLiteSpeedInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Serial        string `json:"serial"`
		AdminPassword string `json:"admin_password"`
		InstallLSPHP  bool   `json:"install_lsphp"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	serial := strings.TrimSpace(req.Serial)
	if serial == "" {
		serial = "TRIAL"
	}
	if err := s.driver.InstallLiteSpeed(serial, req.AdminPassword, req.InstallLSPHP); err != nil {
		s.store.LogActivity("litespeed_install", "LiteSpeed Enterprise", "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("litespeed_install", "LiteSpeed Enterprise", "ok", "LiteSpeed Enterprise kurulumu baslatildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "LiteSpeed Enterprise kurulumu arka planda baslatildi",
	})
}

func (s *Server) handleLiteSpeedLicenseApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Serial string `json:"serial"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	out, err := s.driver.ApplyLiteSpeedLicense(req.Serial)
	if err != nil {
		s.store.LogActivity("litespeed_license", "LiteSpeed Enterprise", "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("litespeed_license", "LiteSpeed Enterprise", "ok", "Lisans anahtari guncellendi")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

func (s *Server) handleLiteSpeedLicenseVerify(w http.ResponseWriter, r *http.Request) {
	out, err := s.driver.VerifyLiteSpeedLicense()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

func (s *Server) handleLiteSpeedLicenseMigrate(w http.ResponseWriter, r *http.Request) {
	out, err := s.driver.MigrateLiteSpeedLicense()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("litespeed_migrate", "LiteSpeed Enterprise", "ok", "Lisans tasima komutu (-m) calistirildi")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

func (s *Server) handleLiteSpeedControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if !s.webMu.TryLock() {
		writeError(w, http.StatusConflict, "Another web server operation is in progress")
		return
	}
	defer s.webMu.Unlock()
	if req.Action != "stop" && s.driver.GetActiveEngine() != "litespeed" {
		writeError(w, http.StatusConflict, "Select this web server before starting it")
		return
	}
	if err := s.driver.ControlLiteSpeed(req.Action); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("litespeed_"+req.Action, "lsws", "ok", "LiteSpeed servis islemi tamamlandi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSwitchWebEngine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Engine string `json:"engine"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	eng := strings.ToLower(strings.TrimSpace(req.Engine))
	if eng != "nginx" && eng != "litespeed" && eng != "openlitespeed" {
		writeError(w, http.StatusBadRequest, "Gecersiz web sunucu motoru (nginx, openlitespeed veya litespeed)")
		return
	}
	if !s.webMu.TryLock() {
		writeError(w, http.StatusConflict, "Another web server operation is in progress")
		return
	}
	defer s.webMu.Unlock()
	sites := s.store.ListSites()
	for _, st := range sites {
		if eng != "nginx" && st.Isolated {
			writeError(w, 409, "Isolated pools require Nginx")
			return
		}
	}
	if err := s.driver.SwitchWebEngine(eng, sites); err != nil {
		s.store.LogActivity("engine_switch", eng, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetWebEngine(eng); err != nil {
		s.store.LogActivity("engine_switch", eng, "error", err.Error())
		writeError(w, http.StatusInternalServerError, "Web server changed, but the selection could not be saved")
		return
	}
	s.store.LogActivity("engine_switch", eng, "ok", "Aktif web sunucusu degistirildi: "+eng)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "web_engine": eng})
}
