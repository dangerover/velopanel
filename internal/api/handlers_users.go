package api

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"velopanel/internal/auth"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type ctxKey string

const sessionCtxKey ctxKey = "velopanel_session_user"

type SessionUser struct {
	Username    string                `json:"username"`
	Role        string                `json:"role"` // "admin" or "site"
	UserID      string                `json:"user_id,omitempty"`
	SiteID      string                `json:"site_id,omitempty"`
	SiteDomain  string                `json:"site_domain,omitempty"`
	Permissions store.SitePermissions `json:"permissions"`
}

func (u *SessionUser) IsAdmin() bool {
	return u != nil && u.Role == "admin"
}

func (u *SessionUser) CanSite(siteID, perm string) bool {
	if u == nil {
		return false
	}
	if u.Role == "admin" {
		return true
	}
	if u.Role != "site" || u.SiteID == "" || u.SiteID != siteID {
		return false
	}
	switch perm {
	case "", "view":
		return true
	case "node":
		if u.Permissions.Node == nil {
			return u.Permissions.PHP
		}
		return *u.Permissions.Node
	case "mail":
		return u.Permissions.Mail == nil || *u.Permissions.Mail
	case "php":
		return u.Permissions.PHP
	case "ssl":
		return u.Permissions.SSL
	case "files":
		return u.Permissions.Files
	case "databases":
		return u.Permissions.Databases
	case "ftp":
		return u.Permissions.FTP
	case "crons":
		return u.Permissions.Crons
	case "logs":
		return u.Permissions.Logs
	case "vhost":
		return u.Permissions.VHost
	case "dns":
		return u.Permissions.DNS
	case "backups":
		return u.Permissions.Backups
	default:
		return false
	}
}

func getSession(r *http.Request) *SessionUser {
	v, _ := r.Context().Value(sessionCtxKey).(*SessionUser)
	return v
}

func (s *Server) resolveSession(r *http.Request) (*SessionUser, bool) {
	claims, ok := s.auth.AuthenticateRequest(r)
	if !ok {
		return nil, false
	}
	if claims.Role == "admin" {
		if !s.validDevice(r, "admin") {
			return nil, false
		}
		admin := s.store.GetAdmin()
		expectedUser := admin.Username
		if s.driver.Mode() == "linux" && !panelAdminOnly() {
			expectedUser = "root"
		}
		if claims.Username != expectedUser && (s.driver.Mode() == "linux" || claims.Username != "root") {
			return nil, false
		}
		if claims.IssuedAt > 0 && !admin.UpdatedAt.IsZero() && claims.IssuedAt+2 < admin.UpdatedAt.Unix() {
			return nil, false
		}
		return &SessionUser{
			Username: expectedUser,
			Role:     "admin",
			Permissions: store.SitePermissions{
				PHP: true, SSL: true, Files: true, Databases: true, FTP: true, Crons: true, Logs: true, VHost: true, DNS: true, Backups: true,
			},
		}, true
	}
	// Site customer user — live check against store so disabling or perm edits apply immediately
	pu, exists := s.store.GetPanelUserByUsername(claims.Username)
	if !exists || !pu.Active || !s.validDevice(r, pu.ID) || !s.clientActive(pu) {
		return nil, false
	}
	if claims.IssuedAt > 0 && !pu.UpdatedAt.IsZero() && claims.IssuedAt+2 < pu.UpdatedAt.Unix() {
		return nil, false
	}
	if claims.SiteID != pu.SiteID && !s.assigned(pu.ID, claims.SiteID) {
		return nil, false
	}
	st, siteExists := s.store.GetSite(claims.SiteID)
	if !siteExists || st.Status == "suspended" {
		return nil, false
	}
	return &SessionUser{
		Username:    pu.Username,
		Role:        "site",
		UserID:      pu.ID,
		SiteID:      st.ID,
		SiteDomain:  st.Domain,
		Permissions: s.userPermissions(pu),
	}, true
}

func (s *Server) requireAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		su, ok := s.resolveSession(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "Oturum gerekli")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/mail/") && !su.CanSite(su.SiteID, "mail") {
			writeError(w, 403, "Mail permission required")
			return
		}
		if su.IsAdmin() && mustEnroll() && r.URL.Path != "/api/account" && !s.enrolled("admin") {
			writeError(w, 403, "Enable MFA first")
			return
		}
		ctx := context.WithValue(r.Context(), sessionCtxKey, su)
		s.track(h, w, r.WithContext(ctx), su)
	}
}

func (s *Server) requireAdmin(h http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		su := getSession(r)
		if !su.IsAdmin() {
			writeError(w, http.StatusForbidden, "Bu islem yalnizca Root (Admin) yetkisi gerektirir")
			return
		}
		h(w, r)
	})
}

func (s *Server) requireSitePerm(perm string, h http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		su := getSession(r)
		if su.IsAdmin() {
			h(w, r)
			return
		}
		siteParam := r.PathValue("id")
		site, ok := s.store.GetSite(siteParam)
		if !ok {
			writeError(w, http.StatusNotFound, "Site bulunamadi")
			return
		}
		if !su.CanSite(site.ID, perm) {
			writeError(w, http.StatusForbidden, "Bu site veya modul icin yetkiniz yok")
			return
		}
		h(w, r)
	})
}

// Admin Panel User CRUD Handlers
var panelUserRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._\-]{2,31}$`)

type panelUserPublic struct {
	ID          string                `json:"id"`
	Username    string                `json:"username"`
	SiteID      string                `json:"site_id"`
	SiteDomain  string                `json:"site_domain"`
	Permissions store.SitePermissions `json:"permissions"`
	Active      bool                  `json:"active"`
	CreatedAt   time.Time             `json:"created_at"`
}

func toPublicPanelUser(u store.PanelUser) panelUserPublic {
	return panelUserPublic{
		ID:          u.ID,
		Username:    u.Username,
		SiteID:      u.SiteID,
		SiteDomain:  u.SiteDomain,
		Permissions: u.Permissions,
		Active:      u.Active,
		CreatedAt:   u.CreatedAt,
	}
}

func (s *Server) handleListPanelUsers(w http.ResponseWriter, r *http.Request) {
	siteID := strings.TrimSpace(r.URL.Query().Get("site_id"))
	raw := s.store.ListPanelUsers(siteID)
	out := make([]panelUserPublic, 0, len(raw))
	for _, u := range raw {
		out = append(out, toPublicPanelUser(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *Server) handleCreatePanelUser(w http.ResponseWriter, r *http.Request) {
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	var req struct {
		Username    string                 `json:"username"`
		Password    string                 `json:"password"`
		SiteID      string                 `json:"site_id"`
		Permissions *store.SitePermissions `json:"permissions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	site, ok := s.store.GetSite(strings.TrimSpace(req.SiteID))
	if !ok {
		writeError(w, http.StatusBadRequest, "Gecerli bir site secin")
		return
	}
	username := strings.TrimSpace(req.Username)
	if !panelUserRe.MatchString(username) {
		writeError(w, http.StatusBadRequest, "Kullanici adi 3-32 karakter olmali (a-z, 0-9, ., _, -)")
		return
	}
	if strings.EqualFold(username, "root") || strings.EqualFold(username, "admin") || strings.EqualFold(username, s.store.GetAdmin().Username) {
		writeError(w, http.StatusConflict, "Bu kullanici adi sistem yoneticisi tarafindan rezerve edilmistir")
		return
	}
	if _, exists := s.store.GetPanelUserByUsername(username); exists {
		writeError(w, http.StatusConflict, "Bu kullanici adi zaten kayitli")
		return
	}
	pass := strings.TrimSpace(req.Password)
	if pass == "" {
		pass = auth.GenerateRandomPassword(14)
	}
	if len(pass) < 6 {
		writeError(w, http.StatusBadRequest, "Sifre en az 6 karakter olmalidir")
		return
	}
	hash, err := auth.HashPassword(pass)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Sifre olusturulamadi")
		return
	}
	perms := store.DefaultSitePermissions()
	if req.Permissions != nil {
		perms = *req.Permissions
	}
	now := time.Now()
	u := store.PanelUser{
		ID:           fmt.Sprintf("usr_%d", now.UnixNano()),
		Username:     username,
		PasswordHash: hash,
		SiteID:       site.ID,
		SiteDomain:   site.Domain,
		Permissions:  perms,
		Active:       true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.UpsertPanelUser(u); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Sync Pure-FTPd account when the user has FTP permission
	if u.Permissions.FTP {
		if err := s.driver.CreateFTPAccount(username, pass, site.RootDir, driver.RuntimeUser(&site)); err == nil {
			_ = s.store.AddFTPAccount(store.FTPAccount{
				ID:         fmt.Sprintf("ftp_%d", time.Now().UnixNano()),
				Username:   username,
				SiteID:     site.ID,
				SiteDomain: site.Domain,
				Directory:  site.RootDir,
				CreatedAt:  time.Now(),
			})
		}
	}
	s.store.LogActivity("panel_user_create", username, "ok", "Site panel & FTP kullanicisi olusturuldu ("+site.Domain+")")
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":     toPublicPanelUser(u),
		"password": pass,
		"ftp_host": s.driver.GetServerPublicIP(),
		"ftp_port": 21,
	})
}

func (s *Server) handleUpdatePanelUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.store.GetPanelUser(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Kullanici bulunamadi")
		return
	}
	var req struct {
		Password    *string                `json:"password"`
		Permissions *store.SitePermissions `json:"permissions"`
		Active      *bool                  `json:"active"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	newPassPlain := ""
	if req.Password != nil && strings.TrimSpace(*req.Password) != "" {
		p := strings.TrimSpace(*req.Password)
		if len(p) < 6 {
			writeError(w, http.StatusBadRequest, "Sifre en az 6 karakter olmalidir")
			return
		}
		h, err := auth.HashPassword(p)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		u.PasswordHash = h
		newPassPlain = p
	}
	if req.Permissions != nil {
		u.Permissions = *req.Permissions
	}
	if req.Active != nil {
		u.Active = *req.Active
	}
	if err := s.store.UpsertPanelUser(u); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !u.Active || newPassPlain != "" {
		s.dropDevices(u.ID)
	}
	// Sync Pure-FTPd on password update or suspension
	if !u.Active || !u.Permissions.FTP {
		_ = s.driver.DeleteFTPAccount(u.Username)
	} else if newPassPlain != "" {
		if st, ok := s.store.GetSite(u.SiteID); ok {
			if err := s.driver.ChangeFTPPassword(u.Username, newPassPlain); err != nil {
				_ = s.driver.CreateFTPAccount(u.Username, newPassPlain, st.RootDir, driver.RuntimeUser(&st))
			}
			if _, exists := s.store.GetFTPAccount(u.Username); !exists {
				_ = s.store.AddFTPAccount(store.FTPAccount{
					ID:         fmt.Sprintf("ftp_%d", time.Now().UnixNano()),
					Username:   u.Username,
					SiteID:     st.ID,
					SiteDomain: st.Domain,
					Directory:  st.RootDir,
					CreatedAt:  time.Now(),
				})
			}
		}
	}
	s.store.LogActivity("panel_user_update", u.Username, "ok", "Site kullanici yetkileri/sifresi guncellendi")
	resp := map[string]any{"user": toPublicPanelUser(u)}
	if newPassPlain != "" {
		resp["password"] = newPassPlain
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDeletePanelUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.store.GetPanelUser(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Kullanici bulunamadi")
		return
	}
	if err := s.store.DeletePanelUser(u.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.dropDevices(u.ID)
	_ = s.driver.DeleteFTPAccount(u.Username)
	if fa, ok := s.store.GetFTPAccount(u.Username); ok {
		_ = s.store.DeleteFTPAccount(fa.ID)
	}
	s.store.LogActivity("panel_user_delete", u.Username, "ok", "Site panel & FTP kullanicisi silindi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
