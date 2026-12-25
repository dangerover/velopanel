package api

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"velopanel/internal/store"
)

// Zero means unlimited. Values are integral to avoid rounding at a quota boundary.
type Plan struct {
	LimitTraffic                                                  bool
	Name                                                          string
	DiskMB, Inodes, TrafficMB, CPU, RAM, Domains, Databases, Mail int64
}
type Subscription struct{ Plan, Owner, Reseller string }
type Hosting struct {
	Plans map[string]Plan
	Sites map[string]Subscription
}
type Resources struct {
	Site, Domain, PHP, Expires                                                               string
	DiskBytes, DiskMB, Inodes, TrafficBytes, TrafficMB, Requests, Errors, Databases, Mail, Domains int64
	Partial                                                                                  bool
}
type HostingService struct {
	mu      sync.Mutex
	usageMu sync.RWMutex
	usage   map[string]Resources
	at      time.Time
}

var planName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9 ._-]{0,47}$")

func (s *Server) savePrivate(name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	p := filepath.Join(s.cfg.DataDir, name+".json")
	f, err := os.CreateTemp(s.cfg.DataDir, ".suite-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), p)
}
func (s *Server) readPrivate(name string, data any) error {
	b, err := os.ReadFile(filepath.Join(s.cfg.DataDir, name+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, data)
}
func (s *Server) plans() (Hosting, error) {
	h := Hosting{map[string]Plan{}, map[string]Subscription{}}
	err := s.readPrivate("subscriptions", &h)
	if h.Plans == nil || h.Sites == nil {
		return h, errors.New("invalid subscription data")
	}
	return h, err
}
func (h Hosting) plan(id string) Plan { return h.Plans[h.Sites[id].Plan] }

func (s *Server) resourceCounts(st store.Site) Resources {
	u := Resources{Site: st.ID, Domain: st.Domain, PHP: st.PHPVersion, Expires: st.SSLExpiresAt, Domains: domainCount(st)}
	for _, d := range s.store.ListDatabases() {
		if d.SiteID == st.ID {
			u.Databases++
		}
	}
	for _, d := range s.store.ListPostgresDBs() {
		if d.SiteID == st.ID {
			u.Databases++
		}
	}
	for _, m := range s.store.ListMailAccounts() {
		if m.Domain == st.Domain {
			u.Mail++
		}
	}
	return u
}
func domainCount(st store.Site) int64 {
	seen := map[string]bool{st.Domain: true}
	for _, a := range st.Aliases {
		if a != "www."+st.Domain {
			seen[a] = true
		}
	}
	return int64(len(seen))
}
func (s *Server) quota(w http.ResponseWriter, id, kind string, n int64) bool {
	h, e := s.plans()
	if e != nil {
		writeError(w, 503, "Subscription storage unavailable")
		return false
	}
	st, ok := s.store.GetSite(id)
	if !ok {
		return true
	}
	p := h.plan(st.ID)
	if p.Name == "" {
		return true
	}
	u := s.resourceCounts(st)
	var limit int64
	switch kind {
	case "databases":
		n += u.Databases
		limit = p.Databases
	case "mail":
		n += u.Mail
		limit = p.Mail
	case "domains":
		limit = p.Domains
	}
	if limit > 0 && n > limit {
		writeError(w, 409, fmt.Sprintf("%s / %s limit: %d", p.Name, kind, limit))
		return false
	}
	return true
}

var accessLine = regexp.MustCompile(`\[\d\d/([A-Za-z]{3}/\d{4}):[^]]+\] "[^"]*" (\d{3}) (\d+|-)`)

func countTraffic(r io.Reader, month string, u *Resources) int64 {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 4096), 1024*1024)
	var bytes int64
	for scan.Scan() {
		m := accessLine.FindStringSubmatch(scan.Text())
		if m == nil || m[1] != month {
			continue
		}
		u.Requests++
		if m[2][0] == '5' {
			u.Errors++
		}
		n, _ := strconv.ParseInt(m[3], 10, 64)
		bytes += n
	}
	if scan.Err() != nil {
		u.Partial = true
	}
	return bytes
}
func measure(ctx context.Context, st store.Site, u *Resources, logs bool) {
	var size int64
	err := filepath.WalkDir(st.RootDir, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			u.Partial = true
			return nil
		}
		u.Inodes++
		if d.Type().IsRegular() {
			info, e := d.Info()
			if e == nil {
				size += info.Size()
			} else {
				u.Partial = true
			}
		}
		return nil
	})
	u.DiskBytes = size
	u.DiskMB = (size + 1048575) / 1048576
	if err != nil {
		u.Partial = true
	}
	if !logs {
		return
	}
	patterns := []string{
		"/var/log/nginx/" + st.Domain + ".access.log*",
		"/var/log/ols/" + st.Domain + ".access.log*",
		"/var/log/lsws/" + st.Domain + ".access.log*",
		"/usr/local/lsws/logs/" + st.Domain + ".access.log*",
		"/usr/local/ols/logs/" + st.Domain + ".access.log*",
		filepath.Join(st.RootDir, "logs", "access.log*"),
	}
	seen := map[string]bool{}
	var paths []string
	for _, pat := range patterns {
		if matched, err := filepath.Glob(pat); err == nil {
			for _, p := range matched {
				if !seen[p] {
					seen[p] = true
					paths = append(paths, p)
				}
			}
		}
	}
	if len(paths) == 0 {
		u.Partial = true
	}
	size = 0
	for _, path := range paths {
		if ctx.Err() != nil {
			u.Partial = true
			break
		}
		f, e := os.Open(path)
		if e != nil {
			u.Partial = true
			continue
		}
		var src io.Reader = f
		if strings.HasSuffix(path, ".gz") {
			z, e := gzip.NewReader(f)
			if e != nil {
				u.Partial = true
				f.Close()
				continue
			}
			src = z
		}
		size += countTraffic(src, time.Now().Format("Jan/2006"), u)
		f.Close()
	}
	u.TrafficBytes = size
	u.TrafficMB = (size + 1048575) / 1048576
}
func (s *Server) collect(ctx context.Context) {
	rows := map[string]Resources{}
	for _, st := range s.store.ListSites() {
		if ctx.Err() != nil {
			return
		}
		u := s.resourceCounts(st)
		measure(ctx, st, &u, s.driver.Mode() == "linux")
		rows[st.ID] = u
	}
	s.hosting.usageMu.Lock()
	s.hosting.usage = rows
	s.hosting.at = time.Now()
	s.hosting.usageMu.Unlock()
}
func (s *Server) usage(st store.Site) Resources {
	s.hosting.usageMu.RLock()
	u, ok := s.hosting.usage[st.ID]
	s.hosting.usageMu.RUnlock()
	v := s.resourceCounts(st)
	v.DiskBytes = u.DiskBytes
	v.DiskMB = u.DiskMB
	v.Inodes = u.Inodes
	v.Requests = u.Requests
	v.TrafficBytes = u.TrafficBytes
	v.TrafficMB = u.TrafficMB
	v.Errors = u.Errors
	v.Partial = u.Partial || !ok
	return v
}
func (s *Server) hostingView(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	h, e := s.plans()
	if e != nil {
		writeError(w, 503, "Invalid plans")
		return
	}
	usage := []Resources{}
	result := Hosting{map[string]Plan{}, map[string]Subscription{}}
	if su.IsAdmin() {
		result = h
	}
	for _, st := range s.store.ListSites() {
		sub := h.Sites[st.ID]
		if !su.IsAdmin() {
			primary, exists := s.store.GetPanelUser(su.UserID)
			if !exists || st.ID != primary.SiteID && sub.Reseller != su.UserID && sub.Owner != su.UserID {
				continue
			}
			safe := Subscription{Plan: sub.Plan}
			if sub.Reseller == su.UserID {
				safe.Reseller = su.UserID
			}
			result.Sites[st.ID] = safe
			if sub.Plan != "" {
				result.Plans[sub.Plan] = h.plan(st.ID)
			}
		}
		usage = append(usage, s.usage(st))
	}
	s.hosting.usageMu.RLock()
	at := s.hosting.at
	s.hosting.usageMu.RUnlock()
	writeJSON(w, 200, map[string]any{"config": result, "usage": usage, "at": at, "userID": su.UserID, "nginx": s.store.GetWebEngine() == "nginx"})
}
func (s *Server) hostingEdit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action, Site string
		Plan         Plan
		Subscription Subscription
	}
	if decodeJSON(r, &in) != nil {
		writeError(w, 400, "Invalid data")
		return
	}
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	h, e := s.plans()
	if e != nil {
		writeError(w, 503, "Invalid plans")
		return
	}
	p := in.Plan
	switch in.Action {
	case "save":
		if !planName.MatchString(p.Name) || strings.TrimSpace(p.Name) != p.Name {
			writeError(w, 400, "Invalid plan name")
			return
		}
		for _, n := range []int64{p.DiskMB, p.Inodes, p.TrafficMB, p.CPU, p.RAM, p.Domains, p.Databases, p.Mail} {
			if n < 0 || n > 1<<40 {
				writeError(w, 400, "Invalid limit")
				return
			}
		}
		h.Plans[p.Name] = p
	case "remove":
		for id, sub := range h.Sites {
			if _, ok := s.store.GetSite(id); ok && sub.Plan == p.Name {
				writeError(w, 409, "Plan in use")
				return
			}
		}
		delete(h.Plans, p.Name)
		for id, sub := range h.Sites {
			if _, ok := s.store.GetSite(id); !ok && sub.Plan == p.Name {
				delete(h.Sites, id)
			}
		}
	case "assign":
		sub := in.Subscription
		st, ok := s.store.GetSite(in.Site)
		if !ok {
			writeError(w, 404, "Unknown site")
			return
		}
		if sub.Plan != "" {
			if _, ok := h.Plans[sub.Plan]; !ok {
				writeError(w, 400, "Unknown plan")
				return
			}
		}
		for _, uid := range []string{sub.Owner, sub.Reseller} {
			if uid != "" {
				if u, ok := s.store.GetPanelUser(uid); !ok || u.ClientOf != "" {
					writeError(w, 400, "Unknown user")
					return
				}
			}
		}
		h.Sites[st.ID] = sub
	default:
		writeError(w, 400, "Unknown action")
		return
	}
	if e = s.savePrivate("subscriptions", h); e != nil {
		writeError(w, 500, "Could not persist plans")
		return
	}
	s.store.LogActivity("plan_"+in.Action, in.Site+p.Name, "ok", getSession(r).Username)
	writeJSON(w, 200, h)
}

func (s *Server) assigned(uid, site string) bool {
	if uid == "" || site == "" {
		return false
	}
	h, err := s.plans()
	sub := h.Sites[site]
	return err == nil && (sub.Owner == uid || sub.Reseller == uid)
}
func (s *Server) switchSite(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	var in struct{ Site string }
	if decodeJSON(r, &in) != nil {
		writeError(w, 400, "Invalid request")
		return
	}
	u, ok := s.store.GetPanelUser(su.UserID)
	st, found := s.store.GetSite(in.Site)
	if !ok || !found || st.Status == "suspended" || (u.SiteID != st.ID && !s.assigned(u.ID, st.ID)) {
		writeError(w, 403, "Unassigned site")
		return
	}
	s.access.mu.Lock()
	defer s.access.mu.Unlock()
	s.issueLocked(w, r, u.Username, "site", st.ID, false)
	s.store.LogActivity("site_switch", st.Domain, "ok", su.Username)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
