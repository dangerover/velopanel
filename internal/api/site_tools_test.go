package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func TestSiteRedirectsPrivacyAndWebApps(t *testing.T) {
	f := setup(t)
	srv, handler, cookie := f.Server, f.routes, f.cookie

	// 1. Create a test site
	siteBody, _ := json.Marshal(map[string]any{
		"domain":      "tools.example.com",
		"php_version": "8.3",
		"preset":      "php",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sites", bytes.NewReader(siteBody))
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create site failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Site store.Site `json:"site"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode site: %v", err)
	}
	siteID := created.Site.ID

	// 2. Add a 301 redirect rule
	rdBody, _ := json.Marshal(map[string]any{
		"source_path":   "/old-blog",
		"target_url":    "https://tools.example.com/blog",
		"status_code":   301,
		"preserve_path": true,
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/sites/"+siteID+"/redirects", bytes.NewReader(rdBody))
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add redirect failed: %d %s", rec.Code, rec.Body.String())
	}
	var afterRd struct {
		Site     store.Site         `json:"site"`
		Redirect store.SiteRedirect `json:"redirect"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &afterRd); err != nil {
		t.Fatalf("decode redirect: %v", err)
	}
	if len(afterRd.Site.Redirects) != 1 || afterRd.Redirect.SourcePath != "/old-blog" || afterRd.Redirect.StatusCode != 301 {
		t.Fatalf("unexpected redirects: %+v", afterRd.Site.Redirects)
	}

	// 3. Add a Directory Privacy (.htpasswd) protection rule
	pdBody, _ := json.Marshal(map[string]any{
		"path":     "/admin",
		"label":    "Admin Panel",
		"username": "alice",
		"password": "secretpassword",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/sites/"+siteID+"/protected-dirs", bytes.NewReader(pdBody))
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert protected dir failed: %d %s", rec.Code, rec.Body.String())
	}
	var afterPD struct {
		Site store.Site `json:"site"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &afterPD); err != nil {
		t.Fatalf("decode protected dir: %v", err)
	}
	if len(afterPD.Site.ProtectedDirs) != 1 || afterPD.Site.ProtectedDirs[0].Path != "/admin" || len(afterPD.Site.ProtectedDirs[0].Users) != 1 {
		t.Fatalf("unexpected protected dirs: %+v", afterPD.Site.ProtectedDirs)
	}
	pdID := afterPD.Site.ProtectedDirs[0].ID

	// 4. Verify Nginx, LiteSpeed Enterprise, and OpenLiteSpeed templates render both directives
	siteVal, ok := srv.store.GetSite(siteID)
	if !ok {
		t.Fatal("site missing from store")
	}
	sitePtr := &siteVal

	nginxCfg := driver.RenderNginxConfig(sitePtr)
	if !strings.Contains(nginxCfg, "rewrite ^/old-blog/?(.*)$ https://tools.example.com/blog/$1 permanent;") {
		t.Fatalf("nginx config missing prefix 301 redirect:\n%s", nginxCfg)
	}
	if !strings.Contains(nginxCfg, `auth_basic "Admin Panel";`) || !strings.Contains(nginxCfg, "auth_basic_user_file ") {
		t.Fatalf("nginx config missing directory privacy auth_basic:\n%s", nginxCfg)
	}

	lswsCfg := driver.RenderLiteSpeedVHost(sitePtr)
	if !strings.Contains(lswsCfg, "RedirectMatch 301 ^/old-blog/?(.*)$ https://tools.example.com/blog/$1") {
		t.Fatalf("lsws config missing redirect:\n%s", lswsCfg)
	}
	if !strings.Contains(lswsCfg, `<Location "/admin">`) || !strings.Contains(lswsCfg, "AuthType Basic") {
		t.Fatalf("lsws config missing directory privacy:\n%s", lswsCfg)
	}

	olsCfg := driver.RenderOLSVHostConfig(sitePtr)
	if !strings.Contains(olsCfg, "RewriteRule ^old-blog/?(.*)$ https://tools.example.com/blog/$1 [R=301,L]") {
		t.Fatalf("ols config missing redirect:\n%s", olsCfg)
	}
	if !strings.Contains(olsCfg, "realm vp_") || !strings.Contains(olsCfg, "context /admin {") {
		t.Fatalf("ols config missing directory privacy:\n%s", olsCfg)
	}

	// 5. Verify Webmail (:8082) & Adminer (:8083) status endpoints & master configs
	for _, tc := range []struct {
		url  string
		key  string
		port int
	}{
		{"/api/webmail/status", "webmail", 8082},
		{"/api/adminer/status", "adminer", 8083},
	} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, tc.url, nil)
		req.AddCookie(cookie)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", tc.url, rec.Code, rec.Body.String())
		}
		var resp map[string]driver.WebAppStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode %s: %v", tc.url, err)
		}
		if resp[tc.key].Port != tc.port {
			t.Fatalf("expected port %d for %s, got %d", tc.port, tc.url, resp[tc.key].Port)
		}
	}

	lswsMaster := driver.RenderLiteSpeedMasterConfig("/etc/velopanel/litespeed/sites")
	if !strings.Contains(lswsMaster, "Listen 8082") || !strings.Contains(lswsMaster, "Listen 8083") {
		t.Fatalf("lsws master config missing 8082/8083:\n%s", lswsMaster)
	}
	olsMaster := driver.RenderOLSMasterConfig([]store.Site{*sitePtr}, store.HostnameConfig{})
	if !strings.Contains(olsMaster, "velopanel-webmail") || !strings.Contains(olsMaster, "velopanel-adminer") {
		t.Fatalf("ols master config missing webmail/adminer:\n%s", olsMaster)
	}

	// 6. Delete redirect & protected dir cleanly
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/sites/"+siteID+"/redirects/"+afterRd.Redirect.ID, nil)
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete redirect failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/sites/"+siteID+"/protected-dirs/"+pdID, nil)
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete protected dir failed: %d %s", rec.Code, rec.Body.String())
	}

	// 7. Verify GET /api/sites includes disk_bytes & bandwidth_bytes
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/sites?refresh=1", nil)
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list sites failed: %d %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Sites []struct {
			ID             string `json:"id"`
			DiskBytes      int64  `json:"disk_bytes"`
			BandwidthBytes int64  `json:"bandwidth_bytes"`
		} `json:"sites"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode sites list: %v", err)
	}
	if len(listResp.Sites) == 0 || listResp.Sites[0].DiskBytes <= 0 {
		t.Fatalf("expected disk_bytes > 0 in GET /api/sites, got %+v", listResp.Sites)
	}
}
