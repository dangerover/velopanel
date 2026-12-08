package api

import (
	"net/http"
)

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	m, err := s.driver.GetMetrics()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sites := s.store.ListSites()
	dbs := s.store.ListDatabases()
	sslCount := 0
	for _, st := range sites {
		if st.SSLEnabled {
			sslCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metrics": m,
		"summary": map[string]int{
			"sites":     len(sites),
			"ssl_sites": sslCount,
			"databases": len(dbs),
		},
	})
}

func (s *Server) handleRestartService(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.driver.RestartService(name); err != nil {
		s.store.LogActivity("service_restart", name, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.LogActivity("service_restart", name, "ok", "Servis yeniden baslatildi")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleActivities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"activities": s.store.ListActivities(25),
	})
}

func (s *Server) handleLiveMonitor(w http.ResponseWriter, r *http.Request) {
	rep, err := s.driver.GetLiveMonitor()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitor": rep})
}
