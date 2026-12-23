package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
	"velopanel/internal/driver"
)

type provisionKey struct{}

func scopedToken(name string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := os.Getenv(name)
		for _, other := range []string{"VP_FLEET_TOKEN", "VP_METRICS_TOKEN", "VP_BILLING_TOKEN"} {
			if other != name && key == os.Getenv(other) {
				writeError(w, 401, "Distinct service tokens required")
				return
			}
		}
		provided := r.Header.Get("Authorization")
		if len(key) < 32 || subtle.ConstantTimeCompare([]byte(provided), []byte("Bearer "+key)) != 1 {
			writeError(w, 401, "Invalid service token")
			return
		}
		h(w, r)
	}
}
func (s *Server) provision(w http.ResponseWriter, r *http.Request) {
	var in struct{ Action, Domain, Username, Password, Package string }
	if decodeJSON(r, &in) != nil {
		writeError(w, 400, "Invalid request")
		return
	}
	in.Domain = strings.ToLower(strings.TrimSpace(in.Domain))
	if driver.ValidateDomain(in.Domain) != nil || s.store.GetWebEngine() != "nginx" {
		writeError(w, 400, "Valid domain and Nginx required")
		return
	}
	s.hosting.mu.Lock()
	defer s.hosting.mu.Unlock()
	h, err := s.plans()
	if err != nil {
		writeError(w, 503, "Plans unavailable")
		return
	}
	st, ok := s.store.GetSite(in.Domain)
	if in.Action == "create" || in.Action == "package" {
		if _, found := h.Plans[in.Package]; !found {
			writeError(w, 400, "Unknown package")
			return
		}
	}
	if in.Action == "create" {
		if ok || len(in.Password) < 12 || len(in.Password) > 72 || strings.TrimSpace(in.Password) != in.Password || !panelUserRe.MatchString(in.Username) {
			writeError(w, 409, "Existing site or invalid credentials")
			return
		}
		b, _ := json.Marshal(map[string]any{"domain": in.Domain, "isolated": true, "include_www": true, "preset": "php", "php_version": "8.3", "create_panel_user": true, "panel_username": in.Username, "panel_password": in.Password})
		r = r.WithContext(context.WithValue(r.Context(), provisionKey{}, true))
		r.Body = io.NopCloser(bytes.NewReader(b))
		result := &provisionResult{}
		s.handleCreateSite(result, r)
		if result.status != 201 {
			writeError(w, 409, "Provisioning failed. Check panel activity.")
			return
		}
		st, ok = s.store.GetSite(in.Domain)
		u, created := s.store.GetPanelUserByUsername(in.Username)
		if !created || !ok || u.SiteID != st.ID {
			writeError(w, 500, "Incomplete provisioning. Check panel.")
			return
		}
	}
	if !ok || !st.BillingManaged {
		writeError(w, 404, "No billing-managed account")
		return
	}
	switch in.Action {
	case "create", "package":
		sub := h.Sites[st.ID]
		sub.Plan = in.Package
		h.Sites[st.ID] = sub
		err = s.savePrivate("subscriptions", h)
	case "suspend", "resume":
		old := st
		st.Status = "active"
		if in.Action == "suspend" {
			st.Status = "suspended"
		}
		err = s.driver.UpdateSiteConfig(&st)
		if err == nil {
			err = s.store.UpsertSite(st)
			if err != nil {
				_ = s.driver.UpdateSiteConfig(&old)
			}
		}
	default:
		writeError(w, 400, "Unsupported action")
		return
	}
	if err != nil {
		writeError(w, 500, "Could not apply requested change")
		return
	}
	s.store.LogActivity("billing_"+in.Action, st.Domain, "ok", "WHMCS")
	writeJSON(w, 200, map[string]any{"success": true, "site": st.ID})
}

type provisionResult struct{ status int }

func (*provisionResult) Header() http.Header         { return http.Header{} }
func (p *provisionResult) WriteHeader(code int)      { p.status = code }
func (*provisionResult) Write(b []byte) (int, error) { return len(b), nil }

type peer struct{ Name, URL, Token, ControlToken string }
type peerInfo struct {
	CanReload         bool
	Name, URL, Status string
	CPU, Disk         float64
	Sites             int
}

func (s *Server) peerMetrics(w http.ResponseWriter, r *http.Request) {
	m, e := s.driver.GetMetrics()
	if e != nil {
		writeError(w, 503, "No data")
		return
	}
	writeJSON(w, 200, peerInfo{CPU: m.CPUPercent, Disk: m.DiskPercent, Sites: len(s.store.ListSites())})
}
func (s *Server) fleet(w http.ResponseWriter, r *http.Request) {
	var peers []peer
	if s.readPrivate("fleet", &peers) != nil {
		writeError(w, 503, "Invalid fleet.json")
		return
	}
	rows := []peerInfo{}
	for _, p := range peers {
		if r.Context().Err() != nil {
			return
		}
		row := peerInfo{CanReload: len(p.ControlToken) >= 32 && p.ControlToken != p.Token, Name: p.Name, URL: p.URL, Status: "offline"}
		u, e := url.Parse(p.URL)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(p.Token) < 32 {
			writeError(w, 400, "Invalid fleet entry")
			return
		}
		c, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		req, e := http.NewRequestWithContext(c, "GET", strings.TrimRight(p.URL, "/")+"/api/v1/metrics", nil)
		if e == nil {
			req.Header.Set("Authorization", "Bearer "+p.Token)
			if res, err := deliveryClient.Do(req); err == nil {
				var data peerInfo
				if res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&data) == nil {
					row.Status = "online"
					row.CPU = data.CPU
					row.Disk = data.Disk
					row.Sites = data.Sites
				}
				res.Body.Close()
			}
		}
		cancel()
		rows = append(rows, row)
	}
	writeJSON(w, 200, rows)
}

// Fleet actions deliberately use a separate credential from monitoring.
func (s *Server) reloadNginx(w http.ResponseWriter, r *http.Request) {
	if s.store.GetWebEngine() != "nginx" || s.driver.Mode() != "linux" {
		writeError(w, 409, "Linux Nginx required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "nginx", "-t").Run() != nil {
		writeError(w, 409, "Invalid Nginx configuration")
		return
	}
	if exec.CommandContext(ctx, "systemctl", "reload", "nginx").Run() != nil {
		writeError(w, 500, "Reload failed")
		return
	}
	s.store.LogActivity("fleet_reload", "nginx", "ok", "Fleet API")
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) fleetReload(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	var peers []peer
	if decodeJSON(r, &in) != nil || s.readPrivate("fleet", &peers) != nil {
		writeError(w, 400, "Invalid request")
		return
	}
	for _, p := range peers {
		if p.Name != in.Name || len(p.ControlToken) < 32 || p.ControlToken == p.Token {
			continue
		}
		u, e := url.Parse(p.URL)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			break
		}
		req, e := http.NewRequestWithContext(r.Context(), "POST", strings.TrimRight(p.URL, "/")+"/api/v1/nginx/reload", nil)
		if e != nil {
			break
		}
		req.Header.Set("Authorization", "Bearer "+p.ControlToken)
		client := *deliveryClient
		client.Timeout = 20 * time.Second
		res, err := client.Do(req)
		if err != nil {
			writeError(w, 502, "Remote request failed")
			return
		}
		defer res.Body.Close()
		var result struct{ OK bool }
		if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&result) != nil || !result.OK {
			writeError(w, 502, "Remote reload failed")
			return
		}
		s.store.LogActivity("fleet_reload", p.Name, "ok", getSession(r).Username)
		writeJSON(w, 200, result)
		return
	}
	writeError(w, 400, "Control disabled")
}
