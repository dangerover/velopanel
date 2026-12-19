package api

import (
	"net/http"

	"velopanel/internal/driver"
)

func (s *Server) handleListPHP(w http.ResponseWriter, r *http.Request) {
	versions, err := s.driver.ListPHPVersions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (s *Server) handleUpdatePHPIni(w http.ResponseWriter, r *http.Request) {
	ver := r.PathValue("version")
	var req driver.PHPIni
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz PHP ayari")
		return
	}
	if err := s.driver.UpdatePHPIni(ver, req); err != nil {
		s.store.LogActivity("php_ini_update", "PHP "+ver, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("php_ini_update", "PHP "+ver, "ok", "php.ini guncellendi ve FPM yeniden baslatildi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRestartPHP(w http.ResponseWriter, r *http.Request) {
	ver := r.PathValue("version")
	if err := s.driver.RestartPHPFPM(ver); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("php_restart", "PHP "+ver, "ok", "PHP-FPM servisi yeniden baslatildi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleInstallPHP(w http.ResponseWriter, r *http.Request) {
	ver := r.PathValue("version")
	if err := s.driver.InstallPHPVersion(ver); err != nil {
		s.store.LogActivity("php_install", "PHP "+ver, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("php_install", "PHP "+ver, "ok", "PHP "+ver+" kurulumu arka planda baslatildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "PHP " + ver + " kurulumu baslatildi",
	})
}

func (s *Server) handlePHPInstallStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.driver.GetPHPInstallStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": st})
}
