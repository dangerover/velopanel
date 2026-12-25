package api

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"github.com/pquerna/otp/totp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"velopanel/internal/auth"
	"velopanel/internal/config"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type fixture struct {
	*testing.T
	*Server
	routes http.Handler
	cookie *http.Cookie
	token  string
}

const loginBody = `{"username":"admin","password":"test-only-password"}`

func setup(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("VP_REQUIRE_ADMIN_MFA", "")
	t.Setenv("VP_BILLING_TOKEN", "")
	dir := t.TempDir()
	st, e := store.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	pass, e := auth.HashPassword("test-only-password")
	if e != nil {
		t.Fatal(e)
	}
	if e = st.SetAdmin("admin", pass); e != nil {
		t.Fatal(e)
	}
	cfg := &config.Config{DataDir: dir, WWWRoot: filepath.Join(dir, "www"), Mode: "mock"}
	s := NewServer(cfg, st, auth.NewManager(strings.Repeat("a", 32)), driver.NewMockDriver(cfg.WWWRoot), nil, nil, fstest.MapFS{})
	f := &fixture{T: t, Server: s, routes: s.Routes()}
	f.call(200, "/api/auth/login", loginBody)
	return f
}
func (f *fixture) call(status int, path, body string) string {
	f.Helper()
	method := "POST"
	if body == "" {
		method = "GET"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if f.cookie != nil {
		req.AddCookie(f.cookie)
	}
	if f.token != "" {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}
	w := httptest.NewRecorder()
	f.routes.ServeHTTP(w, req)
	if w.Code != status {
		f.Fatalf("%s expected %d got %d: %s", path, status, w.Code, w.Body.String())
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.CookieName {
			f.cookie = c
		}
	}
	return w.Body.String()
}
func TestPlanEnforcement(t *testing.T) {
	f := setup(t)
	f.call(201, "/api/sites", `{"domain":"one.example","create_panel_user":true,"panel_username":"sample","panel_password":"sample-pass-01"}`)
	if len(f.store.ListFTPAccounts("")) != 1 {
		t.Fatal("expected synced FTP account for panel user with FTP permission")
	}
	f.call(400, "/api/hosting", `{"Action":"save","Plan":{"Name":"Invalid","RAM":-3}}`)
	f.call(200, "/api/hosting", `{"Action":"save","Plan":{"Name":"Basic","Databases":1}}`)
	f.call(200, "/api/hosting", `{"Action":"assign","Site":"one.example","Subscription":{"Plan":"Basic"}}`)
	f.call(409, "/api/hosting", `{"Action":"remove","Plan":{"Name":"Basic"}}`)
	f.call(200, "/api/auth/login", `{"username":"sample","password":"sample-pass-01"}`)
	f.call(403, "/api/hosting", `{"Action":"remove","Plan":{"Name":"Basic"}}`)
	f.call(201, "/api/databases", `{"name":"exampledb"}`)
	f.call(409, "/api/postgres/databases", `{"name":"otherdb"}`)
}
func TestAccessGrants(t *testing.T) {
	f := setup(t)
	f.call(201, "/api/sites", `{"domain":"first.example"}`)
	f.call(201, "/api/sites", `{"domain":"second.example"}`)
	f.call(201, "/api/sites", `{"domain":"third.example"}`)
	f.call(201, "/api/users", `{"username":"member","password":"member-test-01","site_id":"first.example","permissions":{"php":true,"mail":false,"node":false}}`)
	u, _ := f.store.GetPanelUserByUsername("member")
	f.call(200, "/api/hosting", fmt.Sprintf(`{"Action":"assign","Site":"second.example","Subscription":{"Reseller":%q}}`, u.ID))
	admin := f.cookie
	f.cookie = nil // Customer signs in from an independent browser.
	f.call(200, "/api/auth/login", `{"username":"member","password":"member-test-01"}`)
	f.call(403, "/api/mail/accounts", "")
	f.call(403, "/api/sites/first.example/node/status", "")
	if strings.Contains(f.call(200, "/api/hosting", ""), "third.example") {
		t.Fatal("unassigned site")
	}
	f.call(403, "/api/hosting/switch", `{"Site":"third.example"}`)
	f.call(200, "/api/hosting/switch", `{"Site":"second.example"}`)
	f.call(200, "/api/sites/second.example", "")
	f.call(403, "/api/sites/first.example", "")
	grant := f.cookie
	f.cookie = admin
	f.call(200, "/api/hosting", `{"Action":"assign","Site":"second.example","Subscription":{}}`)
	f.cookie = grant
	f.call(401, "/api/hosting", "")
}
func TestMFAAndDevices(t *testing.T) {
	f := setup(t)
	first := f.cookie
	f.cookie = nil
	f.call(200, "/api/auth/login", loginBody)
	second := f.cookie
	f.call(200, "/api/account", fmt.Sprintf(`{"Action":"revoke","ID":"%s"}`, digest(first.Value)))
	f.cookie = first
	f.call(401, "/api/hosting", "")
	f.cookie = second
	t.Setenv("VP_REQUIRE_ADMIN_MFA", "1")
	f.call(403, "/api/hosting", "")
	var secret struct {
		Secret     string `json:"secret"`
		OTPAuthURL string `json:"otpauth_url"`
		QRDataURL  string `json:"qr_data_url"`
	}
	var codes struct{ Codes []string }
	if e := json.Unmarshal([]byte(f.call(200, "/api/account", `{"Action":"begin","Password":"test-only-password"}`)), &secret); e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(secret.OTPAuthURL, "otpauth://totp/VeloPanel:") {
		t.Fatalf("missing otpauth_url: %q", secret.OTPAuthURL)
	}
	if !strings.HasPrefix(secret.QRDataURL, "data:image/png;base64,") || len(secret.QRDataURL) < 100 {
		t.Fatalf("missing qr_data_url: len=%d", len(secret.QRDataURL))
	}
	code, e := totp.GenerateCode(secret.Secret, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal([]byte(f.call(200, "/api/account", fmt.Sprintf(`{"Action":"enable","Password":"test-only-password","Code":%q}`, code))), &codes); e != nil || len(codes.Codes) != 8 {
		t.Fatal("recovery codes missing")
	}
	f.call(200, "/api/hosting", "")
	active := f.cookie
	f.call(200, "/api/auth/logout", "{}")
	f.cookie = active
	f.call(401, "/api/hosting", "")
	f.cookie = nil
	f.call(401, "/api/auth/login", loginBody)
	data := fmt.Sprintf(`{"username":"admin","password":"test-only-password","code":%q}`, codes.Codes[0])
	f.call(200, "/api/auth/login", data)
	f.cookie = nil
	f.call(401, "/api/auth/login", data)
}
func TestBilling(t *testing.T) {
	f := setup(t)
	f.call(200, "/api/hosting", `{"Action":"save","Plan":{"Name":"Starter"}}`)
	f.call(201, "/api/sites", `{"domain":"unmanaged.example"}`)
	f.cookie = nil
	const api = "/api/v1/provision"
	const create = `{"Action":"create","Domain":"shop.example","Username":"shop01","Password":"sample-password-01","Package":"Starter"}`
	f.call(401, api, create)
	f.token = strings.Repeat("a", 40)
	t.Setenv("VP_BILLING_TOKEN", f.token)
	f.call(401, "/api/v1/metrics", "")
	f.call(404, api, `{"Action":"suspend","Domain":"unmanaged.example"}`)
	f.call(200, api, create)
	f.call(409, api, create)
	f.call(200, api, `{"Action":"suspend","Domain":"shop.example"}`)
	conf, _ := f.driver.GetNginxConfig("shop.example")
	if !strings.Contains(conf, "return 503;") {
		t.Fatal("missing suspension")
	}
	f.call(403, "/api/auth/login", `{"username":"shop01","password":"sample-password-01"}`)
	f.call(200, api, `{"Action":"resume","Domain":"shop.example"}`)
	f.call(200, "/api/auth/login", `{"username":"shop01","password":"sample-password-01"}`)
}
func TestTraffic(t *testing.T) {
	var u Resources
	n := countTraffic(strings.NewReader("x [03/Dec/2026:01:23:45 +0000] \"GET / HTTP/1.1\" 503 135\nx [30/Nov/2026:00:00:00 +0000] \"GET / HTTP/1.1\" 200 21"), "Dec/2026", &u)
	if n != 135 || u.Requests != 1 || u.Errors != 1 {
		t.Fatalf("traffic %d %+v", n, u)
	}
}

func TestResellerScopeAndRevocation(t *testing.T) {
	f := setup(t)
	f.call(201, "/api/sites", `{"domain":"parent.example","create_panel_user":true,"panel_username":"seller","panel_password":"seller-test-01"}`)
	f.call(201, "/api/sites", `{"domain":"client.example"}`)
	u, _ := f.store.GetPanelUserByUsername("seller")
	f.call(200, "/api/hosting", fmt.Sprintf(`{"Action":"assign","Site":"client.example","Subscription":{"Reseller":%q}}`, u.ID))
	admin := f.cookie
	f.cookie = nil
	f.call(200, "/api/auth/login", `{"username":"seller","password":"seller-test-01"}`)
	f.call(403, "/api/hosting/clients", `{"Action":"list","Site":"parent.example"}`)
	const create = `{"Action":"create","Site":"client.example","Username":"newclient","Password":"customer-test-123"}`
	f.call(200, "/api/hosting/clients", create)
	f.call(409, "/api/hosting/clients", create)
	f.cookie = nil
	f.call(200, "/api/auth/login", `{"username":"newclient","password":"customer-test-123"}`)
	f.call(403, "/api/hosting/clients", `{"Site":"client.example","Action":"list"}`)
	f.call(200, "/api/sites/client.example", "")
	child := f.cookie
	f.cookie = admin
	f.call(200, "/api/hosting", `{"Action":"assign","Site":"client.example","Subscription":{}}`)
	f.cookie = child
	f.call(401, "/api/sites/client.example", "")
	f.cookie = admin
	out := f.call(200, "/api/audit", "")
	if strings.Contains(out, "customer-test-123") || !strings.Contains(out, "POST /api/hosting/clients") {
		t.Fatal("unexpected audit fields")
	}
}
func TestTrafficRule(t *testing.T) {
	p := Plan{TrafficMB: 128, LimitTraffic: true}
	if trafficExceeded(p, Resources{TrafficMB: 127}) || !trafficExceeded(p, Resources{TrafficMB: 128}) || trafficExceeded(p, Resources{TrafficMB: 150, Partial: true}) {
		t.Fatal("invalid enforcement")
	}
	p.LimitTraffic = false
	if trafficExceeded(p, Resources{TrafficMB: 999}) {
		t.Fatal("unexpected block")
	}
}
func TestFleetScope(t *testing.T) {
	f := setup(t)
	f.cookie = nil
	f.token = strings.Repeat("x", 36)
	t.Setenv("VP_METRICS_TOKEN", f.token)
	t.Setenv("VP_FLEET_TOKEN", strings.Repeat("z", 36))
	f.call(200, "/api/v1/metrics", "")
	f.call(401, "/api/v1/nginx/reload", "{}")
	f.token = strings.Repeat("z", 36)
	f.call(409, "/api/v1/nginx/reload", "{}")
	t.Setenv("VP_METRICS_TOKEN", f.token)
	f.call(401, "/api/v1/metrics", "")
}
func TestAppInputRules(t *testing.T) {
	for _, path := range []string{"wp-config.php", ".env.local", "private.pem", "test.sql.gz", ".git"} {
		if !excluded(path) {
			t.Fatal(path)
		}
	}
	if excluded("index.php") {
		t.Fatal("missing index")
	}
	if repoRE.MatchString("http://github.com/org/name") || repoRE.MatchString("https://github.com.other.example/a/b") || !repoRE.MatchString("https://gitlab.com/account/project.git") {
		t.Fatal("unexpected Git source acceptance")
	}
	if importName.MatchString("../sample") {
		t.Fatal("invalid account")
	}
}

func TestAccountArchive(t *testing.T) {
	base := t.TempDir()
	f, err := os.Create(filepath.Join(base, "demo.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"archive/homedir/public_html/index.php", "archive/mysql/demo.sql", "archive/homedir/public_html/.env", "archive/homedir/public_html/../hidden.txt", "archive/homedir/public_html/wp-config.php", "archive/homedir/mail/box"} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Size: 2}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
	}
	if err = tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err = gz.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	msg, e := unpackAccount(context.Background(), base, "demo")
	if e != nil || !strings.HasPrefix(msg, "1 web files, 1 SQL files") {
		t.Fatal(msg, e)
	}
	if _, e = unpackAccount(context.Background(), base, "demo"); e == nil {
		t.Fatal("overwrote an existing import")
	}
	if _, e = os.Stat(filepath.Join(base, "demo", "homedir", "public_html", "index.php")); e != nil {
		t.Fatal(e)
	}
}

func TestSessionPersistenceAcrossRestart(t *testing.T) {
	f := setup(t)
	savedCookie := f.cookie
	if savedCookie == nil {
		t.Fatal("expected session cookie after login")
	}
	// Simulate a full server restart with the same DataDir and SessionSecret
	restartedStore, err := store.Open(f.cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	restartedSrv := NewServer(f.cfg, restartedStore, auth.NewManager(strings.Repeat("a", 32)), driver.NewMockDriver(f.cfg.WWWRoot), nil, nil, fstest.MapFS{})
	f2 := &fixture{T: t, Server: restartedSrv, routes: restartedSrv.Routes(), cookie: savedCookie}
	f2.call(200, "/api/hosting", "")
	// Logout on restarted server must persist revocation across another restart
	f2.call(200, "/api/auth/logout", "{}")
	restartedSrv2 := NewServer(f.cfg, restartedStore, auth.NewManager(strings.Repeat("a", 32)), driver.NewMockDriver(f.cfg.WWWRoot), nil, nil, fstest.MapFS{})
	f3 := &fixture{T: t, Server: restartedSrv2, routes: restartedSrv2.Routes(), cookie: savedCookie}
	f3.call(401, "/api/hosting", "")
}
