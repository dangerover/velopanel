package api

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type auditWriter struct {
	http.ResponseWriter
	status int
}

func (w *auditWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *auditWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *auditWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(b)
}

type event struct {
	ID, Actor, Route, Site, Resource string
	At                               time.Time
	Status                           int
}

func (s *Server) auditFile() string {
	return filepath.Join(s.cfg.DataDir, "audit-"+time.Now().UTC().Format("2006-01")+".jsonl")
}
func (s *Server) track(h http.HandlerFunc, w http.ResponseWriter, r *http.Request, su *SessionUser) {
	if r.Method == "GET" || r.Method == "HEAD" || strings.HasPrefix(r.URL.Path, "/api/backups") {
		h(w, r)
		return
	}
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	target := r.PathValue("id")
	if len(target) > 96 {
		target = ""
	}
	e := event{ID: hex.EncodeToString(id), Actor: su.Username, Route: r.Pattern, Site: su.SiteID, Resource: target, At: time.Now().UTC()}
	if strings.Contains(r.Pattern, "/sites/{id}") {
		e.Site = target
	}
	w.Header().Set("X-Request-ID", e.ID)
	writer := &auditWriter{ResponseWriter: w}
	h(writer, r)
	e.Status = writer.status
	if e.Status == 0 {
		e.Status = 200
	}
	f, err := os.OpenFile(s.auditFile(), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		log.Printf("Cannot open audit log: %v", err)
		return
	}
	defer f.Close()
	if err = json.NewEncoder(f).Encode(e); err != nil {
		log.Printf("Cannot write audit log: %v", err)
	}
}
func (s *Server) auditView(w http.ResponseWriter, r *http.Request) {
	rows := []event{}
	f, err := os.Open(s.auditFile())
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, 200, rows)
		return
	}
	if err != nil {
		writeError(w, 500, "Cannot read audit log")
		return
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > 256<<10 {
		_, _ = f.Seek(-256<<10, io.SeekEnd)
	}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var e event
		if json.Unmarshal(scanner.Bytes(), &e) == nil {
			rows = append(rows, e)
		}
	}
	if len(rows) > 100 {
		rows = rows[len(rows)-100:]
	}
	writeJSON(w, 200, rows)
}
