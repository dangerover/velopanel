package driver

import (
	"strings"
	"testing"
	"velopanel/internal/store"
)

func TestPanelPortsAcrossWebEngines(t *testing.T) {
	t.Setenv("VELOPANEL_ADDR", "127.0.0.1:18580")
	t.Setenv("VELOPANEL_TLS_ADDR", ":18581")
	t.Setenv("VELOPANEL_HOSTING_ADDR", ":18582")
	t.Setenv("VELOPANEL_HOSTING_TLS_ADDR", ":18583")
	cfg := store.HostnameConfig{Domain: "panel.example.org", SSLEnabled: true}
	for name, text := range map[string]string{
		"nginx":         RenderNginxHostnameConfig(cfg),
		"openlitespeed": RenderOLSMasterConfig(nil, cfg),
		"litespeed":     RenderLiteSpeedHostnameConfig(cfg),
	} {
		if !strings.Contains(text, "127.0.0.1:18580") || strings.Contains(text, "127.0.0.1:8080") || strings.Contains(text, "%!") {
			t.Fatalf("%s panel backend does not match configured listener", name)
		}
	}
	landing := RenderDefaultLandingHTML("192.0.2.1", cfg)
	for _, port := range []string{":18580", ":18581", ":18582", ":18583"} {
		if !strings.Contains(landing, port) || strings.Contains(landing, "%!") {
			t.Errorf("incorrect landing page port %s", port)
		}
	}
	m := NewMockDriver(t.TempDir())
	if err := m.ConfigureHostname(cfg, nil); err != nil {
		t.Fatal(err)
	}
	info, _ := m.GetHostnameStatus(cfg)
	metrics, _ := m.GetMetrics()
	if info.SystemHostname != metrics.Hostname || info.PanelDirectHTTPSURL != "https://panel.example.org:18581" || info.PanelHTTPURL != "http://127.0.0.1:18580" {
		t.Fatalf("settings and dashboard disagree: %+v", info)
	}
}
