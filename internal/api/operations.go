package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type ToolRequest struct{ Site, Action, Value, Branch, Database string }

var appCommands = map[string][]string{
	"wp-health":         {"wp", "core", "verify-checksums"},
	"wp-plugins":        {"wp", "plugin", "list"},
	"wp-themes":         {"wp", "theme", "list"},
	"wp-maintain":       {"wp", "maintenance-mode", "activate"},
	"wp-live":           {"wp", "maintenance-mode", "deactivate"},
	"wp-update-plugins": {"wp", "plugin", "update", "--all"},
	"wp-update-themes":  {"wp", "theme", "update", "--all"},
	"wp-auto-plugins":   {"wp", "plugin", "auto-updates", "enable", "--all"},
	"wp-auto-themes":    {"wp", "theme", "auto-updates", "enable", "--all"},
	"wp-core":           {"wp", "core", "update"},
	"laravel-status":    {"php", "artisan", "about"},
	"laravel-restart":   {"php", "artisan", "queue:restart"},
	"laravel-cache":     {"php", "artisan", "optimize:clear"},
	"laravel-failed":    {"php", "artisan", "queue:failed"},
	"laravel-maintain":  {"php", "artisan", "down"},
	"laravel-live":      {"php", "artisan", "up"},
	"scan":              {"clamscan", "--recursive", "--infected", "--follow-dir-symlinks=0", "--follow-file-symlinks=0", "."},
}

type cappedLog struct{ bytes.Buffer }

func (b *cappedLog) Write(p []byte) (int, error) {
	n := len(p)
	if free := 64000 - b.Len(); free > 0 {
		b.Buffer.Write(p[:min(free, n)])
	}
	return n, nil
}
func siteCommand(ctx context.Context, st store.Site, cwd string, args ...string) (string, error) {
	if !st.Isolated {
		return "", errors.New("requires an isolated Linux account")
	}
	if _, e := exec.LookPath(args[0]); e != nil {
		return "", fmt.Errorf("install %s on the host first", args[0])
	}
	cmd := exec.CommandContext(ctx, "runuser", append([]string{"-u", driver.RuntimeUser(&st), "--"}, args...)...)
	cmd.Dir = cwd
	cmd.Env = []string{"HOME=" + st.RootDir, "PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	var out cappedLog
	cmd.Stdout = &out
	cmd.Stderr = &out
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	return out.String(), err
}
func (s *Server) tools(w http.ResponseWriter, r *http.Request) {
	var in ToolRequest
	if decodeJSON(r, &in) != nil {
		writeError(w, 400, "Invalid request")
		return
	}
	st, ok := s.store.GetSite(in.Site)
	if !ok {
		writeError(w, 404, "Unknown site")
		return
	}
	if s.driver.Mode() != "linux" {
		writeError(w, 409, "Linux host required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	out, err := s.executeTool(ctx, st, in)
	if err != nil {
		s.store.LogActivity("tool", st.Domain, "error", in.Action)
		writeError(w, 409, err.Error()+" "+out)
		return
	}
	s.store.LogActivity("tool", st.Domain, "ok", in.Action+" by "+getSession(r).Username)
	writeJSON(w, 200, map[string]string{"output": out})
}
func (s *Server) executeTool(ctx context.Context, st store.Site, in ToolRequest) (string, error) {
	dir := filepath.Join(st.RootDir, st.PublicSubdir)
	if args, ok := appCommands[in.Action]; ok {
		args = append([]string{}, args...)
		if strings.HasPrefix(in.Action, "laravel-") {
			if st.Preset != "laravel" {
				return "", errors.New("Laravel site required")
			}
			args[0] = "php" + st.PHPVersion
			dir = st.RootDir
		}
		if in.Action == "scan" {
			dir = st.RootDir
		}
		return siteCommand(ctx, st, dir, args...)
	}
	switch in.Action {
	case "wp-version":
		if !regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`).MatchString(in.Value) {
			return "", errors.New("expected WordPress version such as 6.8.2")
		}
		return siteCommand(ctx, st, dir, "wp", "core", "update", "--version="+in.Value, "--force")
	case "repair":
		return "", s.driver.FixSitePermissions(&st)
	case "limits":
		h, e := s.plans()
		if e != nil {
			return "", e
		}
		p := h.plan(st.ID)
		return "", driver.ApplyLimits(st, p.CPU, p.RAM, p.DiskMB, p.Inodes)
	case "runtime":
		if !st.Isolated {
			return "", errors.New("requires an isolated site")
		}
		return siteCommand(ctx, st, st.RootDir, "ps", "-u", driver.RuntimeUser(&st), "-o", "pid,comm,%cpu,rss")
	case "supervisor-start", "supervisor-stop", "supervisor-status", "supervisor-install":
		return supervisor(ctx, st, in.Action)
	case "cpanel-unpack":
		return unpackAccount(ctx, importBase, in.Value)
	case "stage-sql", "cpanel-sql":
		return s.importSQL(ctx, st, in)
	case "cloudflare":
		return createDNS(ctx, st, in.Value)
	case "stage", "cpanel-preview", "cpanel-import":
		return s.copyTool(ctx, st, in)
	case "deploy", "auto-deploy", "stop-deploy":
		return s.configureDeploy(ctx, st, in)
	}
	return "", errors.New("Unknown tool")
}
func supervisor(ctx context.Context, st store.Site, action string) (string, error) {
	if !st.Isolated || st.Preset != "laravel" || driver.ValidatePHPVersion(st.PHPVersion) != nil || !regexp.MustCompile(`^/[a-zA-Z0-9/._-]+$`).MatchString(st.RootDir) {
		return "", errors.New("isolated Laravel project required")
	}
	name := "queue_" + driver.RuntimeUser(&st)
	args := strings.TrimPrefix(action, "supervisor-")
	if args == "install" {
		config := fmt.Sprintf("[program:%s]\ndirectory=%s\ncommand=/usr/bin/php%s artisan queue:work --sleep=3 --tries=3 --timeout=90\nuser=%s\nautostart=true\nautorestart=true\nstopasgroup=true\nkillasgroup=true\nstopwaitsecs=120\n", name, st.RootDir, st.PHPVersion, driver.RuntimeUser(&st))
		if err := os.WriteFile("/etc/supervisor/conf.d/"+name+".conf", []byte(config), 0644); err != nil {
			return "", err
		}
		if err := exec.CommandContext(ctx, "supervisorctl", "reread").Run(); err != nil {
			return "", err
		}
		args = "update"
	}
	b, err := exec.CommandContext(ctx, "supervisorctl", args, name).CombinedOutput()
	return string(b), err
}
func createDNS(ctx context.Context, st store.Site, address string) (string, error) {
	token, zone := os.Getenv("VP_CF_TOKEN"), os.Getenv("VP_CF_ZONE")
	if token == "" || !regexp.MustCompile("^[a-fA-F0-9]{32}$").MatchString(zone) {
		return "", errors.New("configure VP_CF_TOKEN and VP_CF_ZONE")
	}
	ip := net.ParseIP(address)
	if ip == nil {
		return "", errors.New("invalid IP")
	}
	kind := "A"
	if ip.To4() == nil {
		kind = "AAAA"
	}
	b, _ := json.Marshal(map[string]any{"type": kind, "name": st.Domain, "content": ip.String(), "ttl": 1})
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.cloudflare.com/client/v4/zones/"+zone+"/dns_records", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := deliveryClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("Cloudflare: %s", res.Status)
	}
	return kind + " " + st.Domain + " → " + ip.String(), nil
}
func (s *Server) copyTool(ctx context.Context, st store.Site, in ToolRequest) (string, error) {
	if !st.Isolated {
		return "", errors.New("isolated destination required")
	}
	target := filepath.Join(st.RootDir, st.PublicSubdir)
	var source, owner string
	if in.Action == "stage" {
		orig, ok := s.store.GetSite(in.Value)
		if !ok || orig.ID == st.ID || !orig.Isolated {
			return "", errors.New("select a different isolated source")
		}
		owner = driver.RuntimeUser(&orig)
		source = filepath.Join(orig.RootDir, orig.PublicSubdir)
	} else {
		if !importName.MatchString(in.Value) {
			return "", errors.New("invalid cPanel username")
		}
		source = filepath.Join(importBase, in.Value, "homedir/public_html")
	}
	for _, p := range []string{source, target} {
		if real, e := filepath.EvalSymlinks(p); e != nil || real != p {
			return "", errors.New("expected real source and destination directories")
		}
	}

	list, e := os.ReadDir(target)
	if e != nil {
		return "", e
	}
	for _, entry := range list {
		if entry.Name() != "index.php" && entry.Name() != "index.html" {
			return "", errors.New("use a fresh destination site")
		}
	}
	var files bytes.Buffer
	var total int64
	var count int
	e = filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if excluded(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			info, e := d.Info()
			if e != nil {
				return e
			}
			count++
			total += info.Size()
			rel, e := filepath.Rel(source, path)
			if e != nil {
				return e
			}
			files.WriteString(rel)
			files.WriteByte(0)
			if files.Len() > 64<<20 {
				return errors.New("too many paths")
			}
		}
		return nil
	})
	summary := fmt.Sprintf("%d files / %d bytes. Files only. Database, DNS, credentials and mail require separate migration.", count, total)
	if e != nil || in.Action == "cpanel-preview" {
		return summary, e
	}
	if count == 0 {
		return "", errors.New("empty source")
	}
	// Copy ordinary files only. Do not propagate links, devices, special files or owners.
	args := []string{"tar", "-C", source, "--no-recursion", "--null", "-cf", "-", "-T", "-"}
	if owner != "" {
		args = append([]string{"runuser", "-u", owner, "--"}, args...)
	}
	sender := exec.CommandContext(ctx, args[0], args[1:]...)
	sender.Stdin = &files
	pipe, e := sender.StdoutPipe()
	if e != nil {
		return "", e
	}
	receive := exec.CommandContext(ctx, "runuser", "-u", driver.RuntimeUser(&st), "--", "tar", "--no-same-owner", "--no-same-permissions", "-xf", "-", "-C", target)
	receive.Stdin = pipe
	receive.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	sender.Env = receive.Env
	if e = sender.Start(); e != nil {
		return "", e
	}
	receiveErr := receive.Run()
	pipe.Close()
	sendErr := sender.Wait()
	if receiveErr != nil || sendErr != nil {
		return "", errors.New("incomplete copy; inspect target")
	}
	return summary, s.driver.FixSitePermissions(&st)
}
func excluded(name string) bool {
	return strings.HasPrefix(name, ".env") || name == "wp-config.php" || name == ".git" || strings.Contains(name, ".sql") || strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key")
}
