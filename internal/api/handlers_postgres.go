package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"velopanel/internal/auth"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) handlePostgresStatus(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani yetkiniz yok")
		return
	}
	st, err := s.driver.GetPostgresStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !su.IsAdmin() {
		cp := *st
		cp.InstallLog = ""
		st = &cp
	}
	writeJSON(w, http.StatusOK, map[string]any{"postgres": st})
}

func (s *Server) handlePostgresInstall(w http.ResponseWriter, r *http.Request) {
	if err := s.driver.InstallPostgres(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("postgres_install", "postgresql", "ok", "PostgreSQL kurulumu baslatildi")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "PostgreSQL kurulumu arka planda baslatildi",
	})
}

func (s *Server) handlePostgresControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	act := strings.ToLower(strings.TrimSpace(req.Action))
	if err := s.driver.ControlPostgres(act); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("postgres_control", "postgresql", "ok", "PostgreSQL -> "+act)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListPostgresDBs(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani yetkiniz yok")
		return
	}
	siteFilter := strings.TrimSpace(r.URL.Query().Get("site_id"))
	if !su.IsAdmin() {
		siteFilter = su.SiteID
	}

	dbs := s.store.ListPostgresDBs()
	stats, _ := s.driver.GetPostgresStats()
	sites := s.store.ListSites()
	siteMap := map[string]string{}
	for _, st := range sites {
		siteMap[st.ID] = st.Domain
	}

	type pgResp struct {
		store.PostgresDB
		SiteDomain string  `json:"site_domain,omitempty"`
		SizeMB     float64 `json:"size_mb"`
	}
	out := make([]pgResp, 0, len(dbs))
	for _, db := range dbs {
		if siteFilter != "" && db.SiteID != siteFilter {
			continue
		}
		var sz float64
		if st, ok := stats[db.Name]; ok {
			sz = st.SizeMB
		}
		out = append(out, pgResp{
			PostgresDB: db,
			SiteDomain: siteMap[db.SiteID],
			SizeMB:     sz,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"databases": out})
}

func (s *Server) handleCreatePostgresDB(w http.ResponseWriter, r *http.Request) {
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
	name := strings.ToLower(strings.TrimSpace(req.Name))
	user := strings.ToLower(strings.TrimSpace(req.Username))
	if user == "" {
		user = name
	}
	if err := driver.ValidateDBIdent(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := driver.ValidateDBIdent(user); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pass := strings.TrimSpace(req.Password)
	if pass == "" {
		pass = auth.GenerateRandomPassword(16)
	}
	if len(pass) < 6 {
		writeError(w, http.StatusBadRequest, "Sifre en az 6 karakter olmalidir")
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
	for _, db := range s.store.ListPostgresDBs() {
		if strings.EqualFold(name, db.Name) || strings.EqualFold(user, db.Username) {
			writeError(w, 409, "Database name or user already registered")
			return
		}
	}
	if !s.quota(w, req.SiteID, "databases", 1) {
		return
	}
	if err := s.driver.CreatePostgresDatabase(name, user, pass); err != nil {
		s.store.LogActivity("pg_create", name, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rec := store.PostgresDB{
		ID:        fmt.Sprintf("pg_%d", time.Now().UnixNano()),
		Name:      name,
		Username:  user,
		SiteID:    strings.TrimSpace(req.SiteID),
		CreatedAt: time.Now(),
	}
	if err := s.store.AddPostgresDB(rec); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.store.LogActivity("pg_create", name, "ok", "PostgreSQL veritabani ve kullanici olusturuldu")
	writeJSON(w, http.StatusCreated, map[string]any{
		"database": rec,
		"password": pass,
		"host":     "127.0.0.1",
		"port":     5432,
	})
}

func (s *Server) handleChangePostgresPassword(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani yetkiniz yok")
		return
	}
	id := r.PathValue("id")
	db, ok := s.store.GetPostgresDB(id)
	if !ok {
		writeError(w, http.StatusNotFound, "PostgreSQL veritabani bulunamadi")
		return
	}
	if !su.IsAdmin() && db.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Bu veritabanina erisim yetkiniz yok")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	_ = decodeJSON(r, &req)
	pass := strings.TrimSpace(req.Password)
	if pass == "" {
		pass = auth.GenerateRandomPassword(16)
	}
	if err := s.driver.ChangePostgresPassword(db.Username, pass); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("pg_password", db.Username, "ok", "PostgreSQL kullanici sifresi degistirildi")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"name":     db.Name,
		"username": db.Username,
		"password": pass,
		"host":     "127.0.0.1",
		"port":     5432,
	})
}

func (s *Server) handleExportPostgresDB(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani yetkiniz yok")
		return
	}
	id := r.PathValue("id")
	db, ok := s.store.GetPostgresDB(id)
	if !ok {
		writeError(w, http.StatusNotFound, "PostgreSQL veritabani bulunamadi")
		return
	}
	if !su.IsAdmin() && db.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Bu veritabanina erisim yetkiniz yok")
		return
	}
	sqlBytes, err := s.driver.ExportPostgresSQL(db.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/sql; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", db.Name+"_pg.sql"))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(sqlBytes)
}

func (s *Server) handleDeletePostgresDB(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if !su.IsAdmin() && !su.Permissions.Databases {
		writeError(w, http.StatusForbidden, "Veritabani silme yetkiniz yok")
		return
	}
	id := r.PathValue("id")
	db, ok := s.store.GetPostgresDB(id)
	if !ok {
		writeError(w, http.StatusNotFound, "PostgreSQL veritabani bulunamadi")
		return
	}
	if !su.IsAdmin() && db.SiteID != su.SiteID {
		writeError(w, http.StatusForbidden, "Bu veritabanini silme yetkiniz yok")
		return
	}
	if err := s.driver.DeletePostgresDatabase(db.Name, db.Username); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.store.DeletePostgresDB(id)
	s.store.LogActivity("pg_delete", db.Name, "ok", "PostgreSQL veritabani silindi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
