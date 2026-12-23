package driver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"velopanel/internal/store"
)

var envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func NodeServiceName(domain string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(domain) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "app"
	}
	return "velopanel-node-" + slug + ".service"
}

func NodeOLSProxyName(domain string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(domain) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	slug := strings.Trim(b.String(), "_")
	if slug == "" {
		slug = "app"
	}
	return "node_" + slug
}

func resolveNodeAppDir(site *store.Site) (string, error) {
	if site.Node == nil || strings.TrimSpace(site.Node.AppDir) == "" {
		return filepath.Clean(site.RootDir), nil
	}
	return ResolveSafePath(site.RootDir, site.Node.AppDir)
}

func ValidateNodeConfig(cfg *store.NodeConfig) error {
	if cfg == nil {
		return errors.New("Node.js configuration is missing")
	}
	if cfg.Port < 1024 || cfg.Port > 65535 {
		return errors.New("Node.js port must be between 1024 and 65535")
	}
	switch cfg.Port {
	case 3306, 5432, 6379, 7080, 7081, 8080, 8081, 8443:
		return fmt.Errorf("port %d is reserved for system/panel services; choose another port (e.g. 3000-3999)", cfg.Port)
	}
	cmd := strings.TrimSpace(cfg.StartCommand)
	if cmd == "" {
		return errors.New("start command cannot be empty (e.g. node server.js or npm start)")
	}
	if strings.ContainsAny(cmd, "\r\n\x00") {
		return errors.New("start command must be a single line")
	}
	if len(cmd) > 512 {
		return errors.New("start command is too long")
	}
	return nil
}

func detectNodeRuntime() NodeRuntimeInfo {
	info := NodeRuntimeInfo{}
	if p, err := exec.LookPath("node"); err == nil {
		info.Installed = true
		info.NodePath = p
		if out, err := runCmd(3*time.Second, p, "-v"); err == nil {
			info.NodeVersion = strings.TrimSpace(out)
		}
	}
	if p, err := exec.LookPath("npm"); err == nil {
		info.NPMPath = p
		if out, err := runCmd(3*time.Second, p, "-v"); err == nil {
			info.NPMVersion = strings.TrimSpace(out)
		}
	}
	return info
}

func parsePackageScripts(appDir string) (bool, []string) {
	pkgPath := filepath.Join(appDir, "package.json")
	b, err := os.ReadFile(pkgPath)
	if err != nil {
		return false, nil
	}
	var parsed struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil {
		return true, nil
	}
	var names []string
	for k := range parsed.Scripts {
		names = append(names, k)
	}
	sort.Strings(names)
	return true, names
}

func checkLoopbackPortOpen(port int) bool {
	if port <= 0 {
		return false
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 600*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func sanitizeEnvFile(raw string, port int) string {
	var lines []string
	hasPort := false
	hasNodeEnv := false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if !envKeyRe.MatchString(key) {
			continue
		}
		if key == "PORT" {
			hasPort = true
		}
		if key == "NODE_ENV" {
			hasNodeEnv = true
		}
		lines = append(lines, fmt.Sprintf("%s=%s", key, val))
	}
	if !hasPort && port > 0 {
		lines = append([]string{fmt.Sprintf("PORT=%d", port)}, lines...)
	}
	if !hasNodeEnv {
		lines = append([]string{"NODE_ENV=production"}, lines...)
	}
	return strings.Join(lines, "\n") + "\n"
}

func DefaultStarterNodeServerJS(domain string, port int) string {
	return fmt.Sprintf(`const http = require('http');

const port = Number(process.env.PORT || %d);
const host = process.env.HOST || '127.0.0.1';

const server = http.createServer((req, res) => {
  if (req.url === '/health') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ status: 'ok', domain: %q, node: process.version, uptime: Math.round(process.uptime()) }));
    return;
  }
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
  res.end(`+"`"+`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>%s — Node.js on VeloPanel</title>
  <style>
    body { margin:0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background:#090d16; color:#e2e8f0; display:flex; min-height:100vh; align-items:center; justify-content:center; }
    .card { background:#0f1623; border:1px solid #1e2b45; border-radius:16px; padding:38px; max-width:560px; width:90%%; box-shadow:0 20px 50px rgba(0,0,0,.45); }
    .badge { display:inline-block; background:rgba(16,185,129,.15); color:#34d399; border:1px solid rgba(16,185,129,.35); padding:4px 12px; border-radius:999px; font-size:12px; font-weight:700; margin-bottom:14px; }
    h1 { margin:0 0 10px; font-size:24px; color:#f8fafc; }
    p { margin:0 0 22px; color:#94a3b8; line-height:1.6; font-size:14px; }
    .grid { display:grid; grid-template-columns:1fr 1fr; gap:12px; }
    .stat { background:#090d16; border:1px solid #1a253b; border-radius:10px; padding:12px 14px; }
    .label { font-size:11px; color:#64748b; text-transform:uppercase; letter-spacing:.05em; }
    .val { font-size:15px; font-weight:700; color:#34d399; margin-top:4px; font-family:monospace; }
  </style>
</head>
<body>
  <div class="card">
    <span class="badge">Node.js App Active • VeloPanel</span>
    <h1>%s</h1>
    <p>Your Node.js application is running behind VeloPanel Reverse Proxy with WebSocket &amp; systemd supervision. Upload your app files (Express, Next.js, NestJS, Nuxt, etc.) via File Manager or FTP and configure your start command in the Node.js tab.</p>
    <div class="grid">
      <div class="stat"><div class="label">Runtime</div><div class="val">Node.js ${process.version}</div></div>
      <div class="stat"><div class="label">Loopback Port</div><div class="val">127.0.0.1:${port}</div></div>
    </div>
  </div>
</body>
</html>`+"`"+`);
});

server.listen(port, host, () => {
  console.log('[VeloPanel Node.js] Listening on http://' + host + ':' + port);
});
`, port, domain, domain, domain)
}

func DefaultStarterNodePackageJSON(domain string) string {
	return fmt.Sprintf(`{
  "name": %q,
  "version": "1.0.0",
  "private": true,
  "main": "server.js",
  "scripts": {
    "start": "node server.js"
  }
}
`, strings.ReplaceAll(domain, ".", "-"))
}

func (d *LinuxDriver) GetNodeStatus(site *store.Site) (*NodeAppStatus, error) {
	if err := ValidateDomain(site.Domain); err != nil {
		return nil, err
	}
	svcName := NodeServiceName(site.Domain)
	appDir, err := resolveNodeAppDir(site)
	if err != nil {
		appDir = site.RootDir
	}
	port := 3000
	if site.Node != nil && site.Node.Port > 0 {
		port = site.Node.Port
	}
	hasPkg, scripts := parsePackageScripts(appDir)

	st := &NodeAppStatus{
		Runtime:     detectNodeRuntime(),
		ServiceName: svcName,
		State:       "not-configured",
		Port:        port,
		PortOpen:    checkLoopbackPortOpen(port),
		AppDir:      appDir,
		HasPkgJSON:  hasPkg,
		Scripts:     scripts,
	}

	unitPath := filepath.Join("/etc/systemd/system", svcName)
	if _, err := os.Stat(unitPath); err != nil {
		return st, nil
	}

	out, _ := runCmd(4*time.Second, "systemctl", "show", svcName,
		"--property=ActiveState,UnitFileState,MainPID,MemoryCurrent,ActiveEnterTimestamp")
	for _, line := range strings.Split(out, "\n") {
		kv := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "ActiveState":
			st.State = kv[1]
			st.Active = kv[1] == "active"
		case "UnitFileState":
			st.Enabled = kv[1] == "enabled"
		case "MainPID":
			st.PID, _ = strconv.Atoi(kv[1])
		case "MemoryCurrent":
			if bytes, err := strconv.ParseUint(kv[1], 10, 64); err == nil && bytes < (1<<60) {
				st.MemoryMB = float64(int((float64(bytes)/(1024*1024))*10)) / 10
			}
		case "ActiveEnterTimestamp":
			if kv[1] != "" && st.Active {
				st.Uptime = kv[1]
			}
		}
	}
	return st, nil
}

func (d *LinuxDriver) SyncNodeService(site *store.Site, startNow bool) error {
	if err := ValidateDomain(site.Domain); err != nil {
		return err
	}
	if site.Node == nil {
		return errors.New("Node.js configuration missing")
	}
	if err := ValidateNodeConfig(site.Node); err != nil {
		return err
	}
	appDir, err := resolveNodeAppDir(site)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return err
	}

	// Write managed environment file (.env.velopanel) with strict permissions
	envFilePath := filepath.Join(appDir, ".env.velopanel")
	envContent := sanitizeEnvFile(site.Node.EnvVars, site.Node.Port)
	if err := os.WriteFile(envFilePath, []byte(envContent), 0600); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", RuntimeUser(site)+":"+RuntimeUser(site), envFilePath)

	svcName := NodeServiceName(site.Domain)
	sysIdent := strings.TrimSuffix(svcName, ".service")
	startCmd := strings.TrimSpace(site.Node.StartCommand)

	// Escape '%' for systemd unit syntax
	escapedStart := strings.ReplaceAll(startCmd, "%", "%%")
	escapedDir := strings.ReplaceAll(appDir, "%", "%%")
	escapedEnvFile := strings.ReplaceAll(envFilePath, "%", "%%")

	unit := fmt.Sprintf(`[Unit]
Description=VeloPanel Node.js App — %s
After=network.target mariadb.service

[Service]
Type=simple
User=%s
Group=%s
WorkingDirectory=%s
Environment=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
Environment=HOME=/var/www
Environment=NODE_ENV=production
Environment=HOST=127.0.0.1
Environment=PORT=%d
EnvironmentFile=-%s
ExecStart=/bin/bash -lc %q
Restart=always
RestartSec=3
LimitNOFILE=65535
StandardOutput=journal
StandardError=journal
SyslogIdentifier=%s

[Install]
WantedBy=multi-user.target
`, site.Domain, RuntimeUser(site), RuntimeUser(site), escapedDir, site.Node.Port, escapedEnvFile, escapedStart, sysIdent)

	unitPath := filepath.Join("/etc/systemd/system", svcName)
	if err := os.WriteFile(unitPath, []byte(unit), 0644); err != nil {
		return err
	}

	if _, err := runCmd(10*time.Second, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if site.Node.AutoStart {
		_, _ = runCmd(10*time.Second, "systemctl", "enable", svcName)
	} else {
		_, _ = runCmd(10*time.Second, "systemctl", "disable", svcName)
	}
	if startNow {
		if out, err := runCmd(20*time.Second, "systemctl", "restart", svcName); err != nil {
			return fmt.Errorf("failed to start Node.js service: %s", out)
		}
	}
	return nil
}

func (d *LinuxDriver) RemoveNodeService(site *store.Site) error {
	if err := ValidateDomain(site.Domain); err != nil {
		return err
	}
	svcName := NodeServiceName(site.Domain)
	unitPath := filepath.Join("/etc/systemd/system", svcName)
	if _, err := os.Stat(unitPath); os.IsNotExist(err) {
		return nil
	}
	_, _ = runCmd(15*time.Second, "systemctl", "stop", svcName)
	_, _ = runCmd(10*time.Second, "systemctl", "disable", svcName)
	_ = os.Remove(unitPath)
	_, _ = runCmd(10*time.Second, "systemctl", "daemon-reload")
	return nil
}

func (d *LinuxDriver) ControlNodeApp(site *store.Site, action string) error {
	if err := ValidateDomain(site.Domain); err != nil {
		return err
	}
	if action != "start" && action != "stop" && action != "restart" {
		return errors.New("invalid Node.js action (use start, stop, or restart)")
	}
	svcName := NodeServiceName(site.Domain)
	unitPath := filepath.Join("/etc/systemd/system", svcName)
	if action == "start" || action == "restart" {
		if _, err := os.Stat(unitPath); os.IsNotExist(err) {
			if err := d.SyncNodeService(site, false); err != nil {
				return err
			}
		}
	}
	out, err := runCmd(25*time.Second, "systemctl", action, svcName)
	if err != nil {
		return fmt.Errorf("systemctl %s failed: %s", action, out)
	}
	return nil
}

func (d *LinuxDriver) RunNodeCommand(site *store.Site, action string) (string, error) {
	if err := ValidateDomain(site.Domain); err != nil {
		return "", err
	}
	appDir, err := resolveNodeAppDir(site)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(appDir, "package.json")); err != nil {
		return "", errors.New("package.json not found in application directory")
	}

	var npmArgs []string
	switch action {
	case "install":
		npmArgs = []string{"install", "--no-audit", "--no-fund"}
	case "ci":
		npmArgs = []string{"ci", "--no-audit", "--no-fund"}
	case "build":
		npmArgs = []string{"run", "build"}
	case "prune":
		npmArgs = []string{"prune", "--omit=dev"}
	default:
		return "", fmt.Errorf("unsupported npm action: %q", action)
	}

	npmBin, err := exec.LookPath("npm")
	if err != nil {
		return "", errors.New("npm binary not found on server (Node.js not installed)")
	}

	// Keep the npm cache under the runtime identity
	cacheDir := filepath.Join(site.RootDir, ".npm-cache")
	_ = os.MkdirAll(cacheDir, 0755)
	_, _ = runCmd(5*time.Second, "chown", "-R", RuntimeUser(site)+":"+RuntimeUser(site), cacheDir)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Run the build as the site account without inheriting panel credentials
	cmdStr := fmt.Sprintf("cd %s && npm_config_cache=%s %s %s",
		shellQuote(appDir), shellQuote(cacheDir), shellQuote(npmBin), strings.Join(npmArgs, " "))
	cmd := exec.CommandContext(ctx, "su", "-s", "/bin/bash", RuntimeUser(site), "-c", cmdStr)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + site.RootDir, "NODE_ENV=production"}
	out, runErr := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if len(trimmed) > 16000 {
		trimmed = trimmed[len(trimmed)-16000:]
	}
	if runErr != nil {
		return trimmed, fmt.Errorf("npm %s failed: %v", action, runErr)
	}
	return trimmed, nil
}

func (d *LinuxDriver) GetNodeLogs(site *store.Site, lines int) (string, error) {
	if err := ValidateDomain(site.Domain); err != nil {
		return "", err
	}
	if lines <= 0 || lines > 1000 {
		lines = 120
	}
	svcName := NodeServiceName(site.Domain)
	out, err := runCmd(5*time.Second, "journalctl", "-u", svcName, "-n", strconv.Itoa(lines), "--no-pager", "-o", "short-iso")
	if err != nil && strings.TrimSpace(out) == "" {
		return "No logs available yet for " + svcName, nil
	}
	return out, nil
}
