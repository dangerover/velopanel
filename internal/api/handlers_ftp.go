package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"velopanel/internal/auth"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) handleListFTP(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.FTP {
		writeError(w, http.StatusForbidden, "FTP yetkiniz yok")
		return
	}
	siteID := strings.TrimSpace(r.URL.Query().Get("site_id"))
	if !su.IsAdmin() {
		siteID = su.SiteID
	}
	status, _ := s.driver.GetFTPStatus()
	accounts := s.store.ListFTPAccounts(siteID)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   status,
		"accounts": accounts,
	})
}

func (s *Server) handleCreateFTP(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.FTP {
		writeError(w, http.StatusForbidden, "FTP olusturma yetkiniz yok")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		SiteID   string `json:"site_id"`
		Scope    string `json:"scope"` // "public" (default) or "root"
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if !su.IsAdmin() {
		req.SiteID = su.SiteID
	}
	site, ok := s.store.GetSite(strings.TrimSpace(req.SiteID))
	if !ok {
		writeError(w, http.StatusBadRequest, "Lutfen gecerli bir site secin")
		return
	}
	username := strings.TrimSpace(req.Username)
	if err := driver.ValidateFTPUsername(username); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, exists := s.store.GetFTPAccount(username); exists {
		writeError(w, http.StatusConflict, "Bu FTP kullanici adi zaten mevcut")
		return
	}
	pass := strings.TrimSpace(req.Password)
	if pass == "" {
		pass = auth.GenerateRandomPassword(14)
	}

	dir := filepath.Join(site.RootDir, site.PublicSubdir)
	if req.Scope == "root" {
		dir = site.RootDir
	}

	if err := s.driver.CreateFTPAccount(username, pass, dir, driver.RuntimeUser(&site)); err != nil {
		s.store.LogActivity("ftp_create", username, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	acc := store.FTPAccount{
		ID:         fmt.Sprintf("ftp_%d", time.Now().UnixNano()),
		Username:   username,
		SiteID:     site.ID,
		SiteDomain: site.Domain,
		Directory:  dir,
		CreatedAt:  time.Now(),
	}
	_ = s.store.AddFTPAccount(acc)
	s.store.LogActivity("ftp_create", username, "ok", fmt.Sprintf("%s (%s)", site.Domain, dir))
	writeJSON(w, http.StatusCreated, map[string]any{
		"account":  acc,
		"password": pass,
		"host":     s.driver.GetServerPublicIP(),
		"port":     21,
	})
}

func (s *Server) handleChangeFTPPassword(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.FTP {
		writeError(w, http.StatusForbidden, "FTP yetkiniz yok")
		return
	}
	acc, ok := s.store.GetFTPAccount(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "FTP hesabi bulunamadi")
		return
	}
	if !su.IsAdmin() && acc.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Baska sitenin FTP hesabini degistiremezsiniz")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	pass := strings.TrimSpace(req.Password)
	if pass == "" {
		pass = auth.GenerateRandomPassword(14)
	}
	if err := s.driver.ChangeFTPPassword(acc.Username, pass); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("ftp_passwd", acc.Username, "ok", "FTP sifresi guncellendi")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"username": acc.Username,
		"password": pass,
	})
}

func (s *Server) handleDeleteFTP(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.FTP {
		writeError(w, http.StatusForbidden, "FTP yetkiniz yok")
		return
	}
	acc, ok := s.store.GetFTPAccount(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "FTP hesabi bulunamadi")
		return
	}
	if !su.IsAdmin() && acc.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Baska sitenin FTP hesabini silemezsiniz")
		return
	}
	if err := s.driver.DeleteFTPAccount(acc.Username); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.DeleteFTPAccount(acc.ID)
	s.store.LogActivity("ftp_delete", acc.Username, "ok", "FTP hesabi silindi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
