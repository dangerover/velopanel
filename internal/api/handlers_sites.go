package api

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"velopanel/internal/auth"
	"velopanel/internal/driver"
	"velopanel/internal/store"
)

type siteResponse struct {
	store.Site
	DiskBytes      int64 `json:"disk_bytes"`
	BandwidthBytes int64 `json:"bandwidth_bytes"`
	Requests       int64 `json:"requests"`
}

func (s *Server) siteMetrics(ctx context.Context, st store.Site, forceRefresh bool) (diskBytes, bwBytes, reqs int64) {
	if !forceRefresh {
		s.hosting.usageMu.RLock()
		u, ok := s.hosting.usage[st.ID]
		fresh := ok && !s.hosting.at.IsZero() && time.Since(s.hosting.at) < 5*time.Minute
		s.hosting.usageMu.RUnlock()
		if fresh {
			return u.DiskBytes, u.TrafficBytes, u.Requests
		}
	}
	walkCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	u := s.resourceCounts(st)
	measure(walkCtx, st, &u, s.driver.Mode() == "linux")
	s.hosting.usageMu.Lock()
	if s.hosting.usage == nil {
		s.hosting.usage = map[string]Resources{}
	}
	s.hosting.usage[st.ID] = u
	if s.hosting.at.IsZero() || forceRefresh {
		s.hosting.at = time.Now()
	}
	s.hosting.usageMu.Unlock()
	return u.DiskBytes, u.TrafficBytes, u.Requests
}

func (s *Server) withDiskUsage(ctx context.Context, st store.Site, forceRefresh bool) siteResponse {
	disk, bw, reqs := s.siteMetrics(ctx, st, forceRefresh)
	return siteResponse{
		Site:           st,
		DiskBytes:      disk,
		BandwidthBytes: bw,
		Requests:       reqs,
	}
}

func (s *Server) handleListSites(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "1"
	su := getSession(r)
	if su != nil && !su.IsAdmin() {
		if st, ok := s.store.GetSite(su.SiteID); ok {
			writeJSON(w, http.StatusOK, map[string]any{"sites": []siteResponse{s.withDiskUsage(r.Context(), st, refresh)}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sites": []siteResponse{}})
		return
	}
	list := s.store.ListSites()
	out := make([]siteResponse, 0, len(list))
	for _, st := range list {
		out = append(out, s.withDiskUsage(r.Context(), st, refresh))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sites": out,
	})
}

func (s *Server) handleGetSite(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	if site.SSLEnabled {
		if sslInfo, err := s.driver.CheckSSLInfo(site.Domain); err == nil && sslInfo.Enabled {
			if sslInfo.ExpiresAt != "" {
				site.SSLExpiresAt = sslInfo.ExpiresAt
			}
			if sslInfo.Issuer != "" {
				site.SSLIssuer = sslInfo.Issuer
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"site": s.withDiskUsage(r.Context(), site, false)})
}

func (s *Server) handleCreateSite(w http.ResponseWriter, r *http.Request) {
	if r.Context().Value(provisionKey{}) != true {
		s.hosting.mu.Lock()
		defer s.hosting.mu.Unlock()
	}
	var req struct {
		Isolated         bool     `json:"isolated"`
		Domain           string   `json:"domain"`
		Aliases          []string `json:"aliases"`
		IncludeWWW       bool     `json:"include_www"`
		PHPVersion       string   `json:"php_version"`
		Preset           string   `json:"preset"`
		PublicSubdir     string   `json:"public_subdir"`
		CreateDatabase   bool     `json:"create_database"`
		DatabasePassword string   `json:"database_password"`
		InstallWordPress bool     `json:"install_wordpress"`
		CreatePanelUser  bool     `json:"create_panel_user"`
		PanelUsername    string   `json:"panel_username"`
		PanelPassword    string   `json:"panel_password"`
		NodePort         int      `json:"node_port"`
		NodeStartCommand string   `json:"node_start_command"`
		NodeAppDir       string   `json:"node_app_dir"`
		NodeEnvVars      string   `json:"node_env_vars"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}

	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	if err := driver.ValidateDomain(domain); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, exists := s.store.GetSite(domain); exists {
		writeError(w, http.StatusConflict, "Bu domain zaten ekli")
		return
	}

	// Pre-validate optional custom panel user & DB passwords before provisioning files
	if req.CreatePanelUser {
		if u := strings.TrimSpace(req.PanelUsername); u != "" {
			if !panelUserRe.MatchString(u) {
				writeError(w, http.StatusBadRequest, "Panel username must be 3-32 characters (a-z, 0-9, ., _, -)")
				return
			}
			if strings.EqualFold(u, "root") || strings.EqualFold(u, "admin") || strings.EqualFold(u, s.store.GetAdmin().Username) {
				writeError(w, http.StatusConflict, "Panel username conflicts with admin account")
				return
			}
			if _, exists := s.store.GetPanelUserByUsername(u); exists {
				writeError(w, http.StatusConflict, "Panel username already exists")
				return
			}
		}
		if p := strings.TrimSpace(req.PanelPassword); p != "" && len(p) < 6 {
			writeError(w, http.StatusBadRequest, "Panel user password must be at least 6 characters")
			return
		}
	}
	if req.CreateDatabase {
		if p := strings.TrimSpace(req.DatabasePassword); p != "" && len(p) < 6 {
			writeError(w, http.StatusBadRequest, "Database password must be at least 6 characters")
			return
		}
	}

	preset := strings.ToLower(strings.TrimSpace(req.Preset))
	if preset == "" {
		preset = "php"
	}
	phpVer := strings.TrimSpace(req.PHPVersion)
	if phpVer == "" {
		phpVer = "8.3"
	}
	if preset == "static" || preset == "nodejs" {
		phpVer = "none"
	}
	if err := driver.ValidatePHPVersion(phpVer); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var nodeCfg *store.NodeConfig
	if preset == "nodejs" {
		port := req.NodePort
		if port <= 0 {
			port = s.allocateFreeNodePort("")
		}
		startCmd := strings.TrimSpace(req.NodeStartCommand)
		if startCmd == "" {
			startCmd = "node server.js"
		}
		appDir := strings.Trim(strings.TrimSpace(req.NodeAppDir), "/\\")
		if strings.Contains(appDir, "..") {
			writeError(w, http.StatusBadRequest, "Invalid Node.js app directory")
			return
		}
		nodeCfg = &store.NodeConfig{
			Enabled:      true,
			Port:         port,
			StartCommand: startCmd,
			AppDir:       appDir,
			EnvVars:      req.NodeEnvVars,
			AutoStart:    true,
		}
		if err := driver.ValidateNodeConfig(nodeCfg); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if conflictDomain, used := s.isNodePortUsedByOther(nodeCfg.Port, ""); used {
			writeError(w, http.StatusConflict, fmt.Sprintf("Port %d is already assigned to %s", nodeCfg.Port, conflictDomain))
			return
		}
	}

	pubDir := strings.Trim(strings.TrimSpace(req.PublicSubdir), "/\\")
	if pubDir == "" {
		if preset == "laravel" {
			pubDir = "public"
		} else {
			pubDir = "public_html"
		}
	}

	if strings.Contains(pubDir, "..") || strings.ContainsAny(pubDir, " ;{}\n\r") {
		writeError(w, 400, "Invalid document root")
		return
	}
	if req.Isolated && s.store.GetWebEngine() != "nginx" {
		writeError(w, 409, "Isolation requires Nginx")
		return
	}
	var aliases []string
	if req.IncludeWWW && !strings.HasPrefix(domain, "www.") {
		aliases = append(aliases, "www."+domain)
	}
	for _, a := range req.Aliases {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" && a != domain && driver.ValidateDomain(a) == nil {
			aliases = append(aliases, a)
		}
	}

	now := time.Now()
	site := store.Site{
		BillingManaged: r.Context().Value(provisionKey{}) == true,
		Isolated:       req.Isolated,
		ID:             fmt.Sprintf("site_%d", now.UnixNano()),
		Domain:         domain,
		Aliases:        aliases,
		RootDir:        filepath.Join(s.cfg.WWWRoot, domain),
		PublicSubdir:   pubDir,
		PHPVersion:     phpVer,
		Preset:         preset,
		Node:           nodeCfg,
		Status:         "active",
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.driver.ProvisionSite(&site); err != nil {
		s.store.LogActivity("site_create", domain, "error", err.Error())
		writeError(w, http.StatusInternalServerError, "Site olusturulamadi: "+err.Error())
		return
	}

	if err := s.store.UpsertSite(site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.driver.GetActiveEngine() == "openlitespeed" {
		_ = s.driver.SyncOpenLiteSpeedSites(s.store.ListSites(), true)
	}
	s.store.LogActivity("site_create", domain, "ok", fmt.Sprintf("Preset: %s, PHP %s", preset, phpVer))

	resp := map[string]any{"site": site}

	// Optional auto-database
	if req.CreateDatabase {
		base := sanitizeDBBase(domain)
		dbName := "db_" + base
		dbUser := "u_" + base
		dbPass := strings.TrimSpace(req.DatabasePassword)
		if dbPass == "" {
			dbPass = auth.GenerateRandomPassword(16)
		}
		for _, db := range s.store.ListDatabases() {
			if db.Name == dbName || db.Username == dbUser {
				suffix := digest(site.ID)[:8]
				dbName = "db_" + base + "_" + suffix
				dbUser = "u_" + base + "_" + suffix
				break
			}
		}
		if err := s.driver.CreateDatabase(dbName, dbUser, dbPass); err == nil {
			dbRec := store.Database{
				ID:        fmt.Sprintf("db_%d", time.Now().UnixNano()),
				Name:      dbName,
				Username:  dbUser,
				SiteID:    site.ID,
				CreatedAt: time.Now(),
			}
			_ = s.store.AddDatabase(dbRec)
			resp["database"] = map[string]string{
				"name":     dbName,
				"username": dbUser,
				"password": dbPass,
				"host":     "127.0.0.1",
			}
		} else {
			resp["database_warning"] = err.Error()
		}
	}

	// Optional 1-click WordPress
	if req.InstallWordPress && preset == "wordpress" {
		if err := s.driver.InstallWordPress(&site); err != nil {
			resp["wordpress_warning"] = err.Error()
		} else {
			resp["wordpress_installed"] = true
			s.store.LogActivity("wp_install", domain, "ok", "WordPress dosyalari kuruldu")
		}
	}

	// Optional auto site panel user
	if req.CreatePanelUser {
		puName := strings.TrimSpace(req.PanelUsername)
		if puName == "" {
			puName = sanitizeDBBase(domain)
			if len(puName) < 3 {
				puName = "site_" + puName
			}
		}
		if _, exists := s.store.GetPanelUserByUsername(puName); !exists && !strings.EqualFold(puName, "root") && !strings.EqualFold(puName, "admin") && !strings.EqualFold(puName, s.store.GetAdmin().Username) {
			puPass := strings.TrimSpace(req.PanelPassword)
			if puPass == "" {
				puPass = auth.GenerateRandomPassword(14)
			}
			if hash, err := auth.HashPassword(puPass); err == nil {
				pu := store.PanelUser{
					ID:           fmt.Sprintf("usr_%d", time.Now().UnixNano()),
					Username:     puName,
					PasswordHash: hash,
					SiteID:       site.ID,
					SiteDomain:   site.Domain,
					Permissions:  store.DefaultSitePermissions(),
					Active:       true,
					CreatedAt:    time.Now(),
					UpdatedAt:    time.Now(),
				}
				if err := s.store.UpsertPanelUser(pu); err == nil {
					// Sync Pure-FTPd account so site users can sign in to FTP with their panel password
					if pu.Permissions.FTP {
						if err := s.driver.CreateFTPAccount(puName, puPass, site.RootDir, driver.RuntimeUser(&site)); err == nil {
							_ = s.store.AddFTPAccount(store.FTPAccount{
								ID:         fmt.Sprintf("ftp_%d", time.Now().UnixNano()),
								Username:   puName,
								SiteID:     site.ID,
								SiteDomain: site.Domain,
								Directory:  site.RootDir,
								CreatedAt:  time.Now(),
							})
						}
					}
					resp["panel_user"] = map[string]string{
						"username": puName,
						"password": puPass,
					}
				}
			}
		}
	}

	writeJSON(w, http.StatusCreated, resp)
}

func sanitizeDBBase(domain string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(domain) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if len(res) > 20 {
		res = res[:20]
	}
	if res == "" {
		res = "site"
	}
	return res
}

func (s *Server) handleUpdateSite(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}

	var req struct {
		PHPVersion     *string  `json:"php_version"`
		Preset         *string  `json:"preset"`
		PublicSubdir   *string  `json:"public_subdir"`
		ForceHTTPS     *bool    `json:"force_https"`
		LSCacheEnabled *bool    `json:"lscache_enabled"`
		Aliases        []string `json:"aliases"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}

	su := getSession(r)
	if !su.IsAdmin() {
		if req.Preset != nil && (site.Preset == "nodejs" || *req.Preset == "nodejs") && !su.CanSite(site.ID, "node") {
			writeError(w, 403, "Node.js permission required")
			return
		}
		if (req.PHPVersion != nil || req.Preset != nil || req.PublicSubdir != nil || req.Aliases != nil || req.LSCacheEnabled != nil) && !su.CanSite(site.ID, "php") {
			writeError(w, http.StatusForbidden, "PHP/Site ayarlarini degistirme yetkiniz yok")
			return
		}
		if req.ForceHTTPS != nil && !su.CanSite(site.ID, "ssl") {
			writeError(w, http.StatusForbidden, "SSL ayarlarini degistirme yetkiniz yok")
			return
		}
	}

	if req.PHPVersion != nil {
		if err := driver.ValidatePHPVersion(*req.PHPVersion); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		site.PHPVersion = *req.PHPVersion
	}
	prevPreset := site.Preset
	if req.Preset != nil && *req.Preset != "" {
		site.Preset = *req.Preset
	}
	if site.Preset == "nodejs" {
		site.PHPVersion = "none"
		if site.Node == nil {
			site.Node = &store.NodeConfig{
				Enabled:      true,
				Port:         s.allocateFreeNodePort(site.ID),
				StartCommand: "node server.js",
				AutoStart:    true,
			}
		} else {
			site.Node.Enabled = true
		}
		_ = s.driver.SyncNodeService(&site, prevPreset != "nodejs")
	} else if prevPreset == "nodejs" && site.Preset != "nodejs" {
		if site.Node != nil {
			site.Node.Enabled = false
		}
		_ = s.driver.RemoveNodeService(&site)
	}
	if req.PublicSubdir != nil {
		clean := strings.Trim(strings.TrimSpace(*req.PublicSubdir), "/\\")
		if strings.ContainsAny(clean, " ;{}\n\r") {
			writeError(w, 400, "Invalid document root")
			return
		}
		if clean != "" && !strings.Contains(clean, "..") {
			site.PublicSubdir = clean
		}
	}
	if req.ForceHTTPS != nil {
		site.ForceHTTPS = *req.ForceHTTPS
	}
	if req.LSCacheEnabled != nil {
		site.LSCacheEnabled = *req.LSCacheEnabled
	}
	if req.Aliases != nil {
		var valid []string
		for _, a := range req.Aliases {
			a = strings.ToLower(strings.TrimSpace(a))
			if a != "" && a != site.Domain && driver.ValidateDomain(a) == nil {
				valid = append(valid, a)
			}
		}
		site.Aliases = valid
		if !s.quota(w, site.ID, "domains", domainCount(site)) {
			return
		}
	}

	if err := s.driver.UpdateSiteConfig(&site); err != nil {
		s.store.LogActivity("site_update", site.Domain, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpsertSite(site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.driver.GetActiveEngine() == "openlitespeed" {
		_ = s.driver.SyncOpenLiteSpeedSites(s.store.ListSites(), true)
	}
	s.store.LogActivity("site_update", site.Domain, "ok", fmt.Sprintf("PHP %s, Preset: %s", site.PHPVersion, site.Preset))
	writeJSON(w, http.StatusOK, map[string]any{"site": site})
}

func (s *Server) handleDeleteSite(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	deleteFiles := r.URL.Query().Get("delete_files") == "true"
	if err := s.driver.DeleteSite(&site, deleteFiles); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.DeleteSite(site.ID)
	if s.driver.GetActiveEngine() == "openlitespeed" {
		_ = s.driver.SyncOpenLiteSpeedSites(s.store.ListSites(), true)
	}
	_ = s.store.DeleteCronJobsBySite(site.ID)
	_ = s.store.DeletePanelUsersBySite(site.ID)
	_ = s.driver.SyncCronJobs(s.store.ListCronJobs(""))
	for _, fa := range s.store.ListFTPAccounts(site.ID) {
		_ = s.driver.DeleteFTPAccount(fa.Username)
		_ = s.store.DeleteFTPAccount(fa.ID)
	}
	s.store.LogActivity("site_delete", site.Domain, "ok", "Site kaldirildi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleIssueSSL(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	_ = decodeJSON(r, &req)

	res, err := s.driver.IssueSSL(&site, req.Email)
	if err != nil {
		s.store.LogActivity("ssl_issue", site.Domain, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	site.SSLEnabled = true
	site.ForceHTTPS = true
	site.SSLIssuer = res.Issuer
	site.SSLExpiresAt = res.ExpiresAt
	_ = s.store.UpsertSite(site)
	if s.driver.GetActiveEngine() == "openlitespeed" {
		_ = s.driver.SyncOpenLiteSpeedSites(s.store.ListSites(), true)
	}
	s.store.LogActivity("ssl_issue", site.Domain, "ok", "Let's Encrypt SSL aktif edildi")
	writeJSON(w, http.StatusOK, map[string]any{"site": site, "ssl": res})
}

func (s *Server) handleRenewSSL(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	res, err := s.driver.RenewSSL(site.Domain)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if res.ExpiresAt != "" {
		site.SSLExpiresAt = res.ExpiresAt
		_ = s.store.UpsertSite(site)
	}
	s.store.LogActivity("ssl_renew", site.Domain, "ok", "SSL yenilendi")
	writeJSON(w, http.StatusOK, map[string]any{"site": site, "ssl": res})
}

func (s *Server) handleRemoveSSL(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	if err := s.driver.RemoveSSL(&site); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.store.UpsertSite(site)
	s.store.LogActivity("ssl_remove", site.Domain, "ok", "SSL devre disi birakildi")
	writeJSON(w, http.StatusOK, map[string]any{"site": site})
}

func (s *Server) handleGetNginx(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	engine := r.URL.Query().Get("engine")
	if engine == "" {
		engine = s.driver.GetActiveEngine()
	}
	var cfg string
	var err error
	switch engine {
	case "litespeed":
		cfg, err = s.driver.GetLiteSpeedVHostConfig(site.Domain)
	case "openlitespeed":
		cfg, err = s.driver.GetOLSVHostConfig(site.Domain)
	default:
		cfg, err = s.driver.GetNginxConfig(site.Domain)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"config": cfg, "engine": engine})
}

func (s *Server) handleSaveNginx(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	var req struct {
		Config string `json:"config"`
		Engine string `json:"engine"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Gecersiz istek")
		return
	}
	engine := req.Engine
	if engine == "" {
		engine = s.driver.GetActiveEngine()
	}
	var err error
	switch engine {
	case "litespeed":
		err = s.driver.SaveLiteSpeedVHostConfig(site.Domain, req.Config)
	case "openlitespeed":
		err = s.driver.SaveOLSVHostConfig(site.Domain, req.Config)
	default:
		err = s.driver.SaveNginxConfig(site.Domain, req.Config)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("vhost_edit", site.Domain, "ok", "Ozel "+engine+" yapilandirmasi kaydedildi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	kind := r.URL.Query().Get("type")
	if kind != "access" {
		kind = "error"
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 150
	}
	out, err := s.driver.GetSiteLogs(site.Domain, kind, lines)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"logs": out, "type": kind})
}

func (s *Server) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	kind := r.URL.Query().Get("type")
	if kind != "access" {
		kind = "error"
	}
	if err := s.driver.ClearSiteLogs(site.Domain, kind); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleInstallWordPress(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	if err := s.driver.InstallWordPress(&site); err != nil {
		s.store.LogActivity("wp_install", site.Domain, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("wp_install", site.Domain, "ok", "WordPress son surum kuruldu")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFixPermissions(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site bulunamadi")
		return
	}
	if err := s.driver.FixSitePermissions(&site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("fix_perms", site.Domain, "ok", "www-data dosya izinleri duzeltildi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
