package api

import (
	"net/http"
)

func (s *Server) handleWebmailStatus(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	st, err := s.driver.GetWebmailStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !su.IsAdmin() {
		cp := *st
		cp.InstallLog = ""
		st = &cp
	}
	writeJSON(w, http.StatusOK, map[string]any{"webmail": st})
}

func (s *Server) handleInstallWebmail(w http.ResponseWriter, r *http.Request) {
	if err := s.driver.InstallWebmail(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("webmail_install", "SnappyMail", "ok", "SnappyMail Webmail kurulumu baslatildi (:8082)")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "SnappyMail Webmail kurulumu arka planda baslatildi (Port :8082)",
	})
}

func (s *Server) handleAdminerStatus(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	st, err := s.driver.GetAdminerStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !su.IsAdmin() {
		cp := *st
		cp.InstallLog = ""
		st = &cp
	}
	writeJSON(w, http.StatusOK, map[string]any{"adminer": st})
}

func (s *Server) handleInstallAdminer(w http.ResponseWriter, r *http.Request) {
	if err := s.driver.InstallAdminer(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("adminer_install", "Adminer", "ok", "Adminer (PostgreSQL & MySQL) kurulumu baslatildi (:8083)")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "Adminer (PostgreSQL & MySQL Web Arayuzu) kurulumu baslatildi (Port :8083)",
	})
}
