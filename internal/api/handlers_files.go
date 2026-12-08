package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"velopanel/internal/driver"
)

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	rel := r.URL.Query().Get("path")
	if rel == "" {
		rel = "/" + site.PublicSubdir
	}
	target, err := driver.ResolveSafePath(site.RootDir, rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Dizin okunamadi: "+err.Error())
		return
	}
	var files []driver.FileEntry
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		entryRel := strings.TrimSuffix(filepath.ToSlash(filepath.Clean("/"+rel)), "/") + "/" + e.Name()
		files = append(files, driver.FileEntry{
			Name:    e.Name(),
			Path:    entryRel,
			IsDir:   e.IsDir(),
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"path":  filepath.ToSlash(filepath.Clean("/" + rel)),
		"files": files,
	})
}

func (s *Server) handleReadFile(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	rel := r.URL.Query().Get("path")
	target, err := driver.ResolveSafePath(site.RootDir, rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		writeError(w, http.StatusBadRequest, "Dosya bulunamadi")
		return
	}
	if info.Size() > 2*1024*1024 {
		writeError(w, http.StatusBadRequest, "Dosya tarayicida duzenlemek icin cok buyuk (maks 2 MB)")
		return
	}
	b, err := os.ReadFile(target)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    rel,
		"content": string(b),
		"size":    info.Size(),
	})
}

func (s *Server) handleWriteFile(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	target, err := driver.ResolveSafePath(site.RootDir, req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(target, []byte(req.Content), 0644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.driver.FixSitePermissions(&site)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	target, err := driver.ResolveSafePath(site.RootDir, req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(target, 0755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.driver.FixSitePermissions(&site)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUploadFile(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	// Allow up to 256MB upload for PHP script zips
	r.Body = http.MaxBytesReader(w, r.Body, 256<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "Dosya yuklenemedi (maks 256MB): "+err.Error())
		return
	}
	dirRel := r.FormValue("path")
	if dirRel == "" {
		dirRel = "/" + site.PublicSubdir
	}
	destDir, err := driver.ResolveSafePath(site.RootDir, dirRel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Dosya alinamadi")
		return
	}
	defer file.Close()

	cleanName := filepath.Base(header.Filename)
	destPath := filepath.Join(destDir, cleanName)
	out, err := os.Create(destPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, err = io.Copy(out, file)
	out.Close()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.driver.FixSitePermissions(&site)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "filename": cleanName})
}

func (s *Server) handleUnzipFile(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	zipTarget, err := driver.ResolveSafePath(site.RootDir, req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	count, err := driver.SafeUnzip(zipTarget, filepath.Dir(zipTarget))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Zip acilamadi: "+err.Error())
		return
	}
	_ = s.driver.FixSitePermissions(&site)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": fmt.Sprintf("%d dosya cikarildi", count),
	})
}

func (s *Server) handleRenameFile(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	src, err := driver.ResolveSafePath(site.RootDir, req.From)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dst, err := driver.ResolveSafePath(site.RootDir, req.To)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.Rename(src, dst); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	rel := r.URL.Query().Get("path")
	if rel == "" || rel == "/" {
		writeError(w, http.StatusBadRequest, "Kok dizin silinemez")
		return
	}
	target, err := driver.ResolveSafePath(site.RootDir, rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.RemoveAll(target); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
