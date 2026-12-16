package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"velopanel/internal/driver"
	"velopanel/internal/store"
)

func (s *Server) allocateFreeNodePort(excludeSiteID string) int {
	used := map[int]bool{
		3306: true,
		5432: true,
		6379: true,
		7080: true,
		7081: true,
		8080: true,
		8081: true,
		8443: true,
	}
	for _, st := range s.store.ListSites() {
		if st.ID == excludeSiteID {
			continue
		}
		if st.Node != nil && st.Node.Port > 0 {
			used[st.Node.Port] = true
		}
	}
	for p := 3000; p <= 65000; p++ {
		if !used[p] {
			return p
		}
	}
	return 3000
}

func (s *Server) isNodePortUsedByOther(port int, excludeSiteID string) (string, bool) {
	for _, st := range s.store.ListSites() {
		if st.ID == excludeSiteID {
			continue
		}
		if st.Preset == "nodejs" && st.Node != nil && st.Node.Port == port {
			return st.Domain, true
		}
	}
	return "", false
}

func (s *Server) handleGetNodeStatus(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site not found")
		return
	}
	cfg := site.Node
	if cfg == nil {
		cfg = &store.NodeConfig{
			Enabled:      site.Preset == "nodejs",
			Port:         s.allocateFreeNodePort(site.ID),
			StartCommand: "node server.js",
			AppDir:       "",
			AutoStart:    true,
		}
		site.Node = cfg
	}
	st, err := s.driver.GetNodeStatus(&site)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": st,
		"config": cfg,
		"preset": site.Preset,
	})
}

func (s *Server) handleUpdateNodeConfig(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site not found")
		return
	}
	var req struct {
		Enabled      *bool   `json:"enabled"`
		Port         *int    `json:"port"`
		StartCommand *string `json:"start_command"`
		AppDir       *string `json:"app_dir"`
		EnvVars      *string `json:"env_vars"`
		AutoStart    *bool   `json:"auto_start"`
		RestartNow   *bool   `json:"restart_now"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	if site.Node == nil {
		site.Node = &store.NodeConfig{
			Enabled:      true,
			Port:         s.allocateFreeNodePort(site.ID),
			StartCommand: "node server.js",
			AutoStart:    true,
		}
	}
	if req.Enabled != nil {
		site.Node.Enabled = *req.Enabled
	} else {
		site.Node.Enabled = true
	}
	if req.Port != nil && *req.Port > 0 {
		site.Node.Port = *req.Port
	}
	if site.Node.Port <= 0 {
		site.Node.Port = s.allocateFreeNodePort(site.ID)
	}
	if req.StartCommand != nil {
		site.Node.StartCommand = strings.TrimSpace(*req.StartCommand)
	}
	if site.Node.StartCommand == "" {
		site.Node.StartCommand = "node server.js"
	}
	if req.AppDir != nil {
		clean := strings.Trim(strings.TrimSpace(*req.AppDir), "/\\")
		if strings.Contains(clean, "..") {
			writeError(w, http.StatusBadRequest, "Invalid app directory")
			return
		}
		site.Node.AppDir = clean
	}
	if req.EnvVars != nil {
		site.Node.EnvVars = *req.EnvVars
	}
	if req.AutoStart != nil {
		site.Node.AutoStart = *req.AutoStart
	}

	if err := driver.ValidateNodeConfig(site.Node); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if conflictDomain, used := s.isNodePortUsedByOther(site.Node.Port, site.ID); used {
		writeError(w, http.StatusConflict, fmt.Sprintf("Port %d is already assigned to %s", site.Node.Port, conflictDomain))
		return
	}

	// Ensure site is in nodejs preset when enabling Node.js config
	if site.Node.Enabled && site.Preset != "nodejs" {
		site.Preset = "nodejs"
		site.PHPVersion = "none"
	}

	restartNow := true
	if req.RestartNow != nil {
		restartNow = *req.RestartNow
	}

	if err := s.driver.SyncNodeService(&site, restartNow); err != nil {
		s.store.LogActivity("node_config", site.Domain, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.driver.UpdateSiteConfig(&site); err != nil {
		writeError(w, http.StatusInternalServerError, "Node service saved, but web server config update failed: "+err.Error())
		return
	}
	if err := s.store.UpsertSite(site); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.driver.GetActiveEngine() == "openlitespeed" {
		_ = s.driver.SyncOpenLiteSpeedSites(s.store.ListSites(), true)
	}

	// Brief settle wait so status reflects active PID/port
	if restartNow {
		time.Sleep(600 * time.Millisecond)
	}
	st, _ := s.driver.GetNodeStatus(&site)
	s.store.LogActivity("node_config", site.Domain, "ok", fmt.Sprintf("Port %d, Cmd: %s", site.Node.Port, site.Node.StartCommand))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"site":   site,
		"config": site.Node,
		"status": st,
	})
}

func (s *Server) handleControlNodeApp(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site not found")
		return
	}
	var req struct {
		Action string `json:"action"` // start, stop, restart
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if site.Node == nil {
		site.Node = &store.NodeConfig{
			Enabled:      true,
			Port:         s.allocateFreeNodePort(site.ID),
			StartCommand: "node server.js",
			AutoStart:    true,
		}
		_ = s.store.UpsertSite(site)
	}
	if err := s.driver.ControlNodeApp(&site, action); err != nil {
		s.store.LogActivity("node_"+action, site.Domain, "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	time.Sleep(500 * time.Millisecond)
	st, _ := s.driver.GetNodeStatus(&site)
	s.store.LogActivity("node_"+action, site.Domain, "ok", fmt.Sprintf("Node.js app %s completed", action))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": st,
	})
}

func (s *Server) handleRunNodeNPM(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site not found")
		return
	}
	var req struct {
		Action string `json:"action"` // install, ci, build, prune
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	out, err := s.driver.RunNodeCommand(&site, action)
	st, _ := s.driver.GetNodeStatus(&site)
	if err != nil {
		s.store.LogActivity("node_npm", site.Domain, "error", fmt.Sprintf("npm %s failed", action))
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":     false,
			"error":  err.Error(),
			"output": out,
			"status": st,
		})
		return
	}
	s.store.LogActivity("node_npm", site.Domain, "ok", fmt.Sprintf("npm %s completed", action))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"output": out,
		"status": st,
	})
}

func (s *Server) handleGetNodeLogs(w http.ResponseWriter, r *http.Request) {
	site, ok := s.store.GetSite(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Site not found")
		return
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 120
	}
	logs, err := s.driver.GetNodeLogs(&site, lines)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logs": logs,
	})
}
