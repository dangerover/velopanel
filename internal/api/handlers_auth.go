package api

import (
	"net"
	"net/http"
	"strings"

	"velopanel/internal/auth"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) panelPortsPayload(r *http.Request) map[string]any {
	ports := s.cfg.Ports()
	return map[string]any{
		"panel_mode":       panelModeFromRequest(r),
		"admin_port":       ports.Admin,
		"admin_tls_port":   ports.AdminTLS,
		"hosting_port":     ports.Hosting,
		"hosting_tls_port": ports.HostingTLS,
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{
		"status":  "ok",
		"version": s.cfg.Version,
		"mode":    s.driver.Mode(),
	}
	for k, v := range s.panelPortsPayload(r) {
		resp[k] = v
	}
	writeJSON(w, http.StatusOK, resp)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	// Trust forwarded client IP headers only when proxied from local reverse proxy
	if host == "127.0.0.1" || host == "::1" {
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			if parts := strings.Split(xff, ","); len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
				return strings.TrimSpace(parts[0])
			}
		}
	}
	return host
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.auth.CheckRateLimit(ip) {
		s.store.LogActivity("login_blocked", ip, "error", "Brute-force rate limit triggered (15m lockout)")
		writeError(w, http.StatusTooManyRequests, "Too many failed login attempts. Try again in 15 minutes.")
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request format")
		return
	}
	uname := strings.TrimSpace(req.Username)

	// 1. Check Root Admin (Linux mode: authenticates directly against Linux /etc/shadow root credentials; Mock mode: store admin)
	admin := s.store.GetAdmin()
	if s.driver.Mode() == "linux" && !panelAdminOnly() {
		if auth.EqualUsername(uname, "root") {
			if s.driver.VerifySystemRootPassword(req.Password) {
				if !s.loginDevice(w, r, "root", "admin", "", req.Code) {
					return
				}
				s.store.LogActivity("login", "root", "ok", "Linux root admin login from "+ip)
				resp := map[string]any{
					"mfa_required":       mustEnroll() && !s.enrolled("admin"),
					"username":           "root",
					"uses_root_password": true,
					"role":               "admin",
					"mode":               s.driver.Mode(),
					"version":            s.cfg.Version,
					"permissions": store.SitePermissions{
						PHP: true, SSL: true, Files: true, Databases: true, FTP: true, Crons: true, Logs: true, VHost: true, DNS: true, Backups: true,
					},
				}
				for k, v := range s.panelPortsPayload(r) {
					resp[k] = v
				}
				writeJSON(w, http.StatusOK, resp)
				return
			}
			s.auth.RecordFailure(ip)
			s.store.LogActivity("login_failed", "root", "error", "Failed root login attempt from "+ip)
			writeError(w, http.StatusUnauthorized, "Invalid username or password")
			return
		}
	} else if (auth.EqualUsername(uname, admin.Username) || s.driver.Mode() != "linux" && auth.EqualUsername(uname, "root")) && auth.CheckPassword(admin.PasswordHash, req.Password) {
		if !s.loginDevice(w, r, uname, "admin", "", req.Code) {
			return
		}
		s.store.LogActivity("login", uname, "ok", "Admin login from "+ip)
		resp := map[string]any{
			"mfa_required": mustEnroll() && !s.enrolled("admin"),
			"username":     uname,
			"role":         "admin",
			"mode":         s.driver.Mode(),
			"version":      s.cfg.Version,
			"permissions": store.SitePermissions{
				PHP: true, SSL: true, Files: true, Databases: true, FTP: true, Crons: true, Logs: true, VHost: true, DNS: true, Backups: true,
			},
		}
		for k, v := range s.panelPortsPayload(r) {
			resp[k] = v
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	// 2. Check Site Customer Panel User
	if pu, exists := s.store.GetPanelUserByUsername(uname); exists {
		if !pu.Active || !s.clientActive(pu) {
			writeError(w, http.StatusForbidden, "This site panel account is disabled")
			return
		}
		if auth.CheckPassword(pu.PasswordHash, req.Password) {
			st, siteOK := s.store.GetSite(pu.SiteID)
			if !siteOK || st.Status == "suspended" {
				writeError(w, http.StatusForbidden, "No site linked to this account")
				return
			}
			if !s.loginDevice(w, r, pu.Username, "site", st.ID, req.Code) {
				return
			}
			s.store.LogActivity("site_login", pu.Username, "ok", "Site panel login ("+st.Domain+", "+ip+")")
			resp := map[string]any{
				"username":    pu.Username,
				"role":        "site",
				"site_id":     st.ID,
				"site_domain": st.Domain,
				"permissions": s.userPermissions(pu),
				"mode":        s.driver.Mode(),
				"version":     s.cfg.Version,
			}
			for k, v := range s.panelPortsPayload(r) {
				resp[k] = v
			}
			writeJSON(w, http.StatusOK, resp)
			return
		}
	} else {
		// Equalize response timing to prevent username enumeration
		auth.DummyCheckPassword(req.Password)
	}

	s.auth.RecordFailure(ip)
	s.store.LogActivity("login_failed", uname, "error", "Failed login attempt from "+ip)
	writeError(w, http.StatusUnauthorized, "Invalid username or password")
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.revoke(r)
	s.auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	su, ok := s.resolveSession(r)
	if !ok {
		resp := map[string]any{
			"authenticated": false,
			"mode":          s.driver.Mode(),
			"version":       s.cfg.Version,
		}
		for k, v := range s.panelPortsPayload(r) {
			resp[k] = v
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	resp := map[string]any{
		"mfa_required":       su.IsAdmin() && mustEnroll() && !s.enrolled("admin"),
		"authenticated":      true,
		"username":           su.Username,
		"uses_root_password": su.IsAdmin() && s.driver.Mode() == "linux" && !panelAdminOnly() && su.Username == "root",
		"role":               su.Role,
		"site_id":            su.SiteID,
		"site_domain":        su.SiteDomain,
		"permissions":        su.Permissions,
		"mode":               s.driver.Mode(),
		"version":            s.cfg.Version,
	}
	for k, v := range s.panelPortsPayload(r) {
		resp[k] = v
	}
	writeJSON(w, http.StatusOK, resp)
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
		if s.driver.Mode() == "linux" && !panelAdminOnly() && su.Username == "root" {
			if !s.driver.VerifySystemRootPassword(req.CurrentPassword) {
				writeError(w, http.StatusBadRequest, "Mevcut Linux root sifresi hatali")
				return
			}
			if err := s.driver.ChangeSystemRootPassword(req.NewPassword); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			// Advance admin UpdatedAt to invalidate older sessions
			_ = s.store.SetAdmin(admin.Username, admin.PasswordHash)
			s.issue(w, r, "root", "admin", "")
			s.store.LogActivity("password_change", "root", "ok", "Linux root password updated (older sessions invalidated)")
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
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
		// Re-issue fresh session cookie for current browser while invalidating older sessions
		s.issue(w, r, admin.Username, "admin", "")
		s.store.LogActivity("password_change", admin.Username, "ok", "Admin password updated (older sessions invalidated)")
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
	s.issue(w, r, pu.Username, "site", su.SiteID)
	// Keep Pure-FTPd password synchronized when the site user has FTP access
	if pu.Permissions.FTP {
		if st, ok := s.store.GetSite(pu.SiteID); ok {
			if err := s.driver.ChangeFTPPassword(pu.Username, req.NewPassword); err != nil {
				_ = s.driver.CreateFTPAccount(pu.Username, req.NewPassword, st.RootDir, driver.RuntimeUser(&st))
			}
		}
	}
	s.store.LogActivity("password_change", pu.Username, "ok", "Site kullanicisi panel & FTP sifresini guncelledi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
