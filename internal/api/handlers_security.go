package api

import (
	"net/http"
	"strconv"
)

func (s *Server) handleSecurityStatus(w http.ResponseWriter, r *http.Request) {
	rep, err := s.driver.GetSecurityStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"security":   rep,
		"auth_stats": s.auth.GetRateLimitStats(),
	})
}

func (s *Server) handleFirewallAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port   string `json:"port"`
		Proto  string `json:"proto"`
		Action string `json:"action"`
		FromIP string `json:"from_ip"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if err := s.driver.AddFirewallRule(req.Port, req.Proto, req.Action, req.FromIP); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("firewall_add", req.Port+"/"+req.Proto, "ok", req.Action+" from "+req.FromIP)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFirewallDelete(w http.ResponseWriter, r *http.Request) {
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || idx < 1 {
		writeError(w, http.StatusBadRequest, "Invalid rule index")
		return
	}
	if err := s.driver.DeleteFirewallRule(idx); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("firewall_delete", "rule#"+strconv.Itoa(idx), "ok", "Deleted UFW rule")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSecurityBanIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP   string `json:"ip"`
		Jail string `json:"jail"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if err := s.driver.BanIP(req.IP, req.Jail); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("ip_ban", req.IP, "ok", "Banned via "+req.Jail)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSecurityUnbanIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP   string `json:"ip"`
		Jail string `json:"jail"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if err := s.driver.UnbanIP(req.IP, req.Jail); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("ip_unban", req.IP, "ok", "Unbanned from "+req.Jail)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSecurityHarden(w http.ResponseWriter, r *http.Request) {
	out, err := s.driver.ApplySecurityHardening()
	if err != nil {
		s.store.LogActivity("security_harden", "server", "error", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.LogActivity("security_harden", "server", "ok", "Applied Fail2ban + sysctl + unattended-upgrades hardening")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "log": out})
}
