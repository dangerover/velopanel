package api

import (
	"encoding/json"
	"fmt"
	"github.com/pquerna/otp/totp"
	"net/http"
	"net/http/httptest"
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
	if len(f.store.ListFTPAccounts("")) != 0 {
		t.Fatal("unexpected FTP credential")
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
 f.cookie=nil // Customer signs in from an independent browser.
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
	var secret struct{ Secret string }
	var codes struct{ Codes []string }
	if e := json.Unmarshal([]byte(f.call(200, "/api/account", `{"Action":"begin","Password":"test-only-password"}`)), &secret); e != nil {
		t.Fatal(e)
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
