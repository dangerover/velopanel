package api

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"velopanel/internal/auth"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) handleListDatabases(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani yetkiniz yok")
		return
	}
	siteFilter := strings.TrimSpace(r.URL.Query().Get("site_id"))
	if !su.IsAdmin() {
		siteFilter = su.SiteID
	}
	dbs := s.store.ListDatabases()
	stats, _ := s.driver.GetDatabaseStats()

	type dbView struct {
		store.Database
		SiteDomain string  `json:"site_domain,omitempty"`
		SizeMB     float64 `json:"size_mb"`
		Tables     int     `json:"tables"`
	}
	out := make([]dbView, 0, len(dbs))
	for _, db := range dbs {
		if siteFilter != "" && db.SiteID != siteFilter {
			continue
		}
		v := dbView{Database: db}
		if db.SiteID != "" {
			if st, ok := s.store.GetSite(db.SiteID); ok {
				v.SiteDomain = st.Domain
			}
		}
		if st, ok := stats[db.Name]; ok {
			v.SizeMB = st.SizeMB
			v.Tables = st.Tables
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"databases": out})
}

func (s *Server) handleCreateDatabase(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani olusturma yetkiniz yok")
		return
	}
	var req struct {
		Name     string `json:"name"`
		Username string `json:"username"`
		Password string `json:"password"`
		SiteID   string `json:"site_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	if !su.IsAdmin() {
		req.SiteID = su.SiteID
	}
	name := strings.TrimSpace(req.Name)
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = name
	}
	pass := strings.TrimSpace(req.Password)
	if pass == "" {
		pass = auth.GenerateRandomPassword(16)
	}
	if err := driver.ValidateDBIdent(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := driver.ValidateDBIdent(user); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	if req.SiteID != "" {
		st, ok := s.store.GetSite(req.SiteID)
		if !ok {
			writeError(w, 400, "Unknown site")
			return
		}
		req.SiteID = st.ID
	}
	for _, db := range s.store.ListDatabases() {
		if strings.EqualFold(name, db.Name) || strings.EqualFold(user, db.Username) {
			writeError(w, 409, "Database name or user already registered")
			return
		}
	}
	if !s.quota(w, req.SiteID, "databases", 1) {
		return
	}
	if err := s.driver.CreateDatabase(name, user, pass); err != nil {
		s.store.LogActivity("db_create", name, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rec := store.Database{
		ID:        fmt.Sprintf("db_%d", time.Now().UnixNano()),
		Name:      name,
		Username:  user,
		SiteID:    req.SiteID,
		CreatedAt: time.Now(),
	}
	_ = s.store.AddDatabase(rec)
	s.store.LogActivity("db_create", name, "ok", "MariaDB veritabani ve kullanici olusturuldu")
	writeJSON(w, http.StatusCreated, map[string]any{
		"database": rec,
		"password": pass,
		"host":     "127.0.0.1",
	})
}

func (s *Server) handleDeleteDatabase(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani silme yetkiniz yok")
		return
	}
	db, ok := s.store.GetDatabase(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Veritabani bulunamadi")
		return
	}
	if !su.IsAdmin() && db.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Baska bir sitenin veritabanini silemezsiniz")
		return
	}
	if err := s.driver.DeleteDatabase(db.Name, db.Username); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.DeleteDatabase(db.ID)
	s.store.LogActivity("db_delete", db.Name, "ok", "Veritabani silindi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleChangeDatabasePassword(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani yetkiniz yok")
		return
	}
	db, ok := s.store.GetDatabase(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Veritabani bulunamadi")
		return
	}
	if !su.IsAdmin() && db.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Baska bir sitenin veritabani sifresini degistiremezsiniz")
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
		pass = auth.GenerateRandomPassword(16)
	}
	if len(pass) < 6 {
		writeError(w, http.StatusBadRequest, "MySQL sifresi en az 6 karakter olmalidir")
		return
	}
	if err := s.driver.ChangeDatabasePassword(db.Name, db.Username, pass); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("db_passwd", db.Name, "ok", "MySQL kullanici sifresi guncellendi ("+db.Username+")")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"name":     db.Name,
		"username": db.Username,
		"password": pass,
		"host":     "127.0.0.1",
	})
}

func (s *Server) handleUpdateDatabaseSite(w http.ResponseWriter, r *http.Request) {
	db, ok := s.store.GetDatabase(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Veritabani bulunamadi")
		return
	}
	var req struct {
		SiteID string `json:"site_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	sid := strings.TrimSpace(req.SiteID)
	if sid != "" {
		st, exists := s.store.GetSite(sid)
		if !exists {
			writeError(w, http.StatusBadRequest, "Secilen site bulunamadi")
			return
		}
		sid = st.ID
	}
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	if db.SiteID != sid && !s.quota(w, sid, "databases", 1) {
		return
	}
	db.SiteID = sid
	if err := s.store.UpdateDatabase(db); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("db_assign", db.Name, "ok", "Veritabani site baglantisi guncellendi")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "database": db})
}

func (s *Server) handleExportDatabase(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani yetkiniz yok")
		return
	}
	db, ok := s.store.GetDatabase(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Veritabani bulunamadi")
		return
	}
	if !su.IsAdmin() && db.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Baska bir sitenin veritabanini indiremezsiniz")
		return
	}
	data, err := s.driver.ExportDatabaseSQL(db.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/sql; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", db.Name+".sql"))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handlePhpMyAdminStatus(w http.ResponseWriter, r *http.Request) {
	installed := false
	if s.driver.Mode() == "mock" {
		installed = true
	} else if _, err := os.Stat("/usr/share/velopanel-pma/index.php"); err == nil {
		installed = true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"installed": installed,
		"port":      8081,
		"path":      "/",
	})
}
