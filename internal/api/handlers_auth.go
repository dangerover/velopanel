package api

import (
	"net"
	"net/http"
	"strings"

	"velopanel/internal/auth"
	"velopanel/internal/store"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.cfg.Version,
		"mode":    s.driver.Mode(),
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.auth.CheckRateLimit(ip) {
		writeError(w, http.StatusTooManyRequests, "Cok fazla basarisiz giris denemesi. 5 dakika sonra tekrar deneyin.")
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek formati")
		return
	}
	uname := strings.TrimSpace(req.Username)

	// 1. Check Root Admin
	admin := s.store.GetAdmin()
	if uname == admin.Username && auth.CheckPassword(admin.PasswordHash, req.Password) {
		s.auth.ClearFailures(ip)
		s.auth.SetSessionCookie(w, r, admin.Username, "admin", "")
		s.store.LogActivity("login", admin.Username, "ok", "Root panele giris yapildi ("+ip+")")
		writeJSON(w, http.StatusOK, map[string]any{
			"username": admin.Username,
			"role":     "admin",
			"mode":     s.driver.Mode(),
			"version":  s.cfg.Version,
			"permissions": store.SitePermissions{
				PHP: true, SSL: true, Files: true, Databases: true, FTP: true, Crons: true, Logs: true, VHost: true,
			},
		})
		return
	}

	// 2. Check Site Customer Panel User
	if pu, exists := s.store.GetPanelUserByUsername(uname); exists {
		if !pu.Active {
			writeError(w, http.StatusForbidden, "Bu site panel hesabi devre disi birakilmis")
			return
		}
		if auth.CheckPassword(pu.PasswordHash, req.Password) {
			st, siteOK := s.store.GetSite(pu.SiteID)
			if !siteOK {
				writeError(w, http.StatusForbidden, "Bu kullaniciya bagli site bulunamadi")
				return
			}
			s.auth.ClearFailures(ip)
			s.auth.SetSessionCookie(w, r, pu.Username, "site", st.ID)
			s.store.LogActivity("site_login", pu.Username, "ok", "Site paneline giris yapildi ("+st.Domain+", "+ip+")")
			writeJSON(w, http.StatusOK, map[string]any{
				"username":    pu.Username,
				"role":        "site",
				"site_id":     st.ID,
				"site_domain": st.Domain,
				"permissions": pu.Permissions,
				"mode":        s.driver.Mode(),
				"version":     s.cfg.Version,
			})
			return
		}
	}

	s.auth.RecordFailure(ip)
	writeError(w, http.StatusUnauthorized, "Kullanici adi veya sifre hatali")
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	su, ok := s.resolveSession(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"mode":          s.driver.Mode(),
			"version":       s.cfg.Version,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      su.Username,
		"role":          su.Role,
		"site_id":       su.SiteID,
		"site_domain":   su.SiteDomain,
		"permissions":   su.Permissions,
		"mode":          s.driver.Mode(),
		"version":       s.cfg.Version,
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "Yeni sifre en az 8 karakter olmalidir")
		return
	}

	if su.IsAdmin() {
		admin := s.store.GetAdmin()
		if !auth.CheckPassword(admin.PasswordHash, req.CurrentPassword) {
			writeError(w, http.StatusBadRequest, "Mevcut sifre hatali")
			return
		}
		hash, err := auth.HashPassword(req.NewPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Sifre olusturulamadi")
			return
		}
		if err := s.store.SetAdmin(admin.Username, hash); err != nil {
			writeError(w, http.StatusInternalServerError, "Sifre kaydedilemedi")
			return
		}
		s.store.LogActivity("password_change", admin.Username, "ok", "Yonetici sifresi guncellendi")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}

	// Site user self password change
	pu, ok := s.store.GetPanelUser(su.UserID)
	if !ok {
		writeError(w, http.StatusNotFound, "Kullanici bulunamadi")
		return
	}
	if !auth.CheckPassword(pu.PasswordHash, req.CurrentPassword) {
		writeError(w, http.StatusBadRequest, "Mevcut sifre hatali")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Sifre olusturulamadi")
		return
	}
	pu.PasswordHash = hash
	if err := s.store.UpsertPanelUser(pu); err != nil {
		writeError(w, http.StatusInternalServerError, "Sifre kaydedilemedi")
		return
	}
	// Keep Pure-FTPd password synchronized when the site user changes their password
	if st, ok := s.store.GetSite(pu.SiteID); ok {
		if err := s.driver.ChangeFTPPassword(pu.Username, req.NewPassword); err != nil {
			_ = s.driver.CreateFTPAccount(pu.Username, req.NewPassword, st.RootDir)
		}
	}
	s.store.LogActivity("password_change", pu.Username, "ok", "Site kullanicisi panel & FTP sifresini guncelledi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
