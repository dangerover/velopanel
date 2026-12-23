package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) applySiteVHostSync(site *store.Site) error {
	if err := s.driver.UpdateSiteConfig(site); err != nil {
		return err
	}
	if err := s.store.UpsertSite(*site); err != nil {
		return err
	}
	if s.driver.GetActiveEngine() == "openlitespeed" {
		_ = s.driver.SyncOpenLiteSpeedSites(s.store.ListSites(), true)
	}
	return nil
}

// --- Site Redirects (301 / 302) ---

func (s *Server) handleAddSiteRedirect(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		SourcePath   string `json:"source_path"`
		TargetURL    string `json:"target_url"`
		StatusCode   int    `json:"status_code"`
		PreservePath bool   `json:"preserve_path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	src, err := driver.ValidateRedirectPath(req.SourcePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dst, err := driver.ValidateRedirectTarget(req.TargetURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	code := 301
	if req.StatusCode == 302 {
		code = 302
	}
	for _, existing := range site.Redirects {
		if strings.EqualFold(existing.SourcePath, src) {
			writeError(w, http.StatusConflict, "Bu kaynak yol icin zaten yonlendirme var")
			return
		}
	}
	rec := store.SiteRedirect{
		ID:           fmt.Sprintf("rd_%d", time.Now().UnixNano()),
		SourcePath:   src,
		TargetURL:    dst,
		StatusCode:   code,
		PreservePath: req.PreservePath,
		CreatedAt:    time.Now(),
	}
	site.Redirects = append(site.Redirects, rec)
	if err := s.applySiteVHostSync(&site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("site_redirect_add", site.Domain, "ok", fmt.Sprintf("%d %s -> %s", code, src, dst))
	writeJSON(w, http.StatusCreated, map[string]any{"site": site, "redirect": rec})
}

func (s *Server) handleDeleteSiteRedirect(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	rid := strings.TrimSpace(r.PathValue("rid"))
	next := make([]store.SiteRedirect, 0, len(site.Redirects))
	found := false
	for _, rd := range site.Redirects {
		if rd.ID == rid {
			found = true
			continue
		}
		next = append(next, rd)
	}
	if !found {
		writeError(w, http.StatusNotFound, "Yonlendirme bulunamadi")
		return
	}
	site.Redirects = next
	if err := s.applySiteVHostSync(&site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("site_redirect_del", site.Domain, "ok", "Yonlendirme silindi")
	writeJSON(w, http.StatusOK, map[string]any{"site": site})
}

// --- Directory Privacy (.htpasswd) ---

func (s *Server) handleUpsertProtectedDir(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		Path     string `json:"path"`
		Label    string `json:"label"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	dirPath, err := driver.ValidateProtectedPath(req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	username := strings.TrimSpace(req.Username)
	if err := driver.ValidateHtpasswdUser(username); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Password) < 4 {
		writeError(w, http.StatusBadRequest, "Sifre en az 4 karakter olmalidir")
		return
	}

	idx := -1
	for i := range site.ProtectedDirs {
		if site.ProtectedDirs[i].Path == dirPath {
			idx = i
			break
		}
	}
	var dirID string
	if idx >= 0 {
		dirID = site.ProtectedDirs[idx].ID
		if strings.TrimSpace(req.Label) != "" {
			site.ProtectedDirs[idx].Label = strings.TrimSpace(req.Label)
		}
	} else {
		dirID = fmt.Sprintf("pd_%d", time.Now().UnixNano())
		label := strings.TrimSpace(req.Label)
		if label == "" {
			label = "Protected: " + dirPath
		}
		site.ProtectedDirs = append(site.ProtectedDirs, store.ProtectedDir{
			ID:        dirID,
			Path:      dirPath,
			Label:     label,
			Users:     []string{},
			CreatedAt: time.Now(),
		})
		idx = len(site.ProtectedDirs) - 1
	}

	if err := s.driver.SyncProtectedDirPassword(site.ID, dirID, username, req.Password); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hasUser := false
	for _, u := range site.ProtectedDirs[idx].Users {
		if u == username {
			hasUser = true
			break
		}
	}
	if !hasUser {
		site.ProtectedDirs[idx].Users = append(site.ProtectedDirs[idx].Users, username)
	}

	if err := s.applySiteVHostSync(&site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("site_privacy_set", site.Domain, "ok", fmt.Sprintf("%s (%s)", dirPath, username))
	writeJSON(w, http.StatusOK, map[string]any{"site": site})
}

func (s *Server) handleDeleteProtectedDir(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	did := strings.TrimSpace(r.PathValue("did"))
	next := make([]store.ProtectedDir, 0, len(site.ProtectedDirs))
	found := false
	for _, pd := range site.ProtectedDirs {
		if pd.ID == did {
			found = true
			continue
		}
		next = append(next, pd)
	}
	if !found {
		writeError(w, http.StatusNotFound, "Korumali dizin bulunamadi")
		return
	}
	_ = s.driver.DeleteProtectedDirFile(site.ID, did)
	site.ProtectedDirs = next
	if err := s.applySiteVHostSync(&site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("site_privacy_del", site.Domain, "ok", "Dizin korumasi kaldirildi")
	writeJSON(w, http.StatusOK, map[string]any{"site": site})
}

func (s *Server) handleDeleteProtectedDirUser(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	did := strings.TrimSpace(r.PathValue("did"))
	uname := strings.TrimSpace(r.PathValue("username"))
	idx := -1
	for i := range site.ProtectedDirs {
		if site.ProtectedDirs[i].ID == did {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, http.StatusNotFound, "Korumali dizin bulunamadi")
		return
	}
	_ = s.driver.RemoveProtectedDirUser(site.ID, did, uname)
	filtered := make([]string, 0, len(site.ProtectedDirs[idx].Users))
	for _, u := range site.ProtectedDirs[idx].Users {
		if u != uname {
			filtered = append(filtered, u)
		}
	}
	if len(filtered) == 0 {
		_ = s.driver.DeleteProtectedDirFile(site.ID, did)
		site.ProtectedDirs = append(site.ProtectedDirs[:idx], site.ProtectedDirs[idx+1:]...)
	} else {
		site.ProtectedDirs[idx].Users = filtered
	}
	if err := s.applySiteVHostSync(&site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site": site})
}
