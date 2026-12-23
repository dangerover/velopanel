package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"velopanel/internal/driver"
)

type AlertState struct {
	Active   map[string]string
	Channels []string
	Failed   []string
	Checked  time.Time
	Pending  map[string][]string
}
type NotifyService struct {
	mu    sync.RWMutex
	state AlertState
}

func (s *Server) MonitorHosting(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		s.collect(ctx)
		if s.driver.Mode() == "linux" {
			s.checkAlerts(ctx)
			s.pollDeploy(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
func (s *Server) alertsView(w http.ResponseWriter, r *http.Request) {
	s.alerts.mu.RLock()
	defer s.alerts.mu.RUnlock()
	writeJSON(w, 200, s.alerts.state)
}
func checkServiceAlerts(active map[string]string, m *driver.SystemMetrics) {
	web := driver.WebService(m.WebEngine)
	found := false
	for _, svc := range m.Services {
		if svc.Name == web {
			found = true
		} else if svc.Name != "mariadb" {
			continue
		}
		switch svc.Status {
		case "failed", "inactive":
			active[svc.Name] = svc.Label + " down"
		case "unknown", "":
			active[svc.Name] = svc.Label + " status unavailable"
		}
	}
	if !found {
		active[web] = "Selected web server missing: " + web
	}
}

func (s *Server) checkAlerts(ctx context.Context) {
	now := time.Now()
	active := map[string]string{}
	h, e := s.plans()
	if e != nil {
		return
	}
	m, err := s.driver.GetMetrics()
	if err != nil {
		active["metrics"] = "Metrics unavailable"
	} else {
		if m.DiskPercent >= 85 {
			active["disk"] = "Disk usage above 85%"
		}
		checkServiceAlerts(active, m)
	}
	for _, st := range s.store.ListSites() {
		if ctx.Err() != nil {
			return
		}
		u, p := s.usage(st), h.plan(st.ID)
		if st.Isolated && s.store.GetWebEngine() == "nginx" {
			if err := driver.ApplyTrafficLimit(st.ID, trafficExceeded(p, u)); err != nil {
				active[st.Domain+"/enforcement"] = st.Domain + " cannot update traffic limit"
			}
		}
		for k, v := range map[string][2]int64{"disk": {u.DiskMB, p.DiskMB}, "inodes": {u.Inodes, p.Inodes}, "traffic": {u.TrafficMB, p.TrafficMB}, "mail": {u.Mail, p.Mail}, "databases": {u.Databases, p.Databases}} {
			if v[1] > 0 && v[0] >= v[1] {
				active[st.Domain+"/"+k] = st.Domain + " " + k + " quota reached"
			}
		}
		if date := map[string]string{"7.4": "2022-11-28", "8.1": "2025-12-31", "8.2": "2026-12-31", "8.3": "2027-12-31", "8.4": "2028-12-31", "8.5": "2029-12-31", "8.6": "2030-12-31"}[u.PHP]; date != "" && date <= now.AddDate(0, 0, 60).Format("2006-01-02") {
			active[st.Domain+"/php"] = st.Domain + " PHP " + u.PHP + " support ends " + date
		}
		if st.SSLEnabled {
			info, err := s.driver.CheckSSLInfo(st.Domain)
			if err != nil || info == nil || !info.Enabled || info.ExpiresAt != "" && info.ExpiresAt <= now.AddDate(0, 0, 14).Format("2006-01-02") {
				active[st.Domain+"/ssl"] = st.Domain + " TLS certificate requires attention"
			}
		}
		if st.Status == "active" && os.Getenv("VP_MONITOR_HTTP") == "1" {
			req, err := http.NewRequestWithContext(ctx, "HEAD", "http://127.0.0.1/", nil)
			if err == nil {
				req.Host = st.Domain
				res, err := deliveryClient.Do(req)
				if err != nil || res.StatusCode >= 500 {
					active[st.Domain+"/http"] = st.Domain + " local HTTP check failed"
				}
				if res != nil {
					res.Body.Close()
				}
			}
		}
	}
	old := AlertState{}
	if s.readPrivate("alerts", &old) != nil {
		return
	}
	next := AlertState{Active: active, Checked: now, Pending: map[string][]string{}}
	changes := []string{}
	for k, v := range active {
		if old.Active[k] != v {
			changes = append(changes, "OPEN "+v)
		}
	}
	for k, v := range old.Active {
		if active[k] == "" {
			changes = append(changes, "RESOLVED "+v)
		}
	}
	for name, send := range channels(ctx) {
		next.Channels = append(next.Channels, name)
		msgs := append(old.Pending[name], changes...)
		if len(msgs) > 100 {
			msgs = msgs[len(msgs)-100:]
		}
		for len(msgs) > 0 {
			n := min(len(msgs), 10)
			if !send(strings.Join(msgs[:n], "\n")) {
				next.Failed = append(next.Failed, name)
				next.Pending[name] = msgs
				break
			}
			msgs = msgs[n:]
		}
	}
	if len(changes) > 0 {
		s.store.LogActivity("monitor", "hosting", "ok", strings.Join(changes, "\n"))
	}
	s.alerts.mu.Lock()
	s.alerts.state = next
	s.alerts.mu.Unlock()
	if s.savePrivate("alerts", next) != nil {
		s.store.LogActivity("monitor", "alerts", "error", "Cannot save alert state")
	}
}

var deliveryClient = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func channels(ctx context.Context) map[string]func(string) bool {
	senders := map[string]func(string) bool{}
	post := func(dest string, payload any) bool {
		b, _ := json.Marshal(payload)
		req, e := http.NewRequestWithContext(ctx, "POST", dest, bytes.NewReader(b))
		if e != nil || req.URL.Scheme != "https" {
			return false
		}
		req.Header.Set("Content-Type", "application/json")
		res, e := deliveryClient.Do(req)
		if e != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode/100 == 2
	}
	if hook := os.Getenv("VP_WEBHOOK"); hook != "" {
		senders["Webhook"] = func(msg string) bool { return post(hook, map[string]string{"text": msg}) }
	}
	if token, id := os.Getenv("VP_TELEGRAM_TOKEN"), os.Getenv("VP_TELEGRAM_CHAT"); token != "" && id != "" {
		senders["Telegram"] = func(msg string) bool {
			return post("https://api.telegram.org/bot"+url.PathEscape(token)+"/sendMessage", map[string]string{"chat_id": id, "text": msg})
		}
	}
	if dest := os.Getenv("VP_MAIL_TO"); dest != "" && !strings.ContainsAny(dest, "\r\n") && strings.Contains(dest, "@") {
		senders["Email"] = func(msg string) bool {
			c, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(c, "/usr/sbin/sendmail", "-i", "--", dest)
			cmd.Stdin = strings.NewReader(fmt.Sprintf("To: %s\nSubject: VeloPanel alerts\n\n%s\n", dest, msg))
			return cmd.Run() == nil
		}
	}
	return senders
}

func trafficExceeded(p Plan, u Resources) bool {
	return p.LimitTraffic && p.TrafficMB > 0 && !u.Partial && u.TrafficMB >= p.TrafficMB
}
