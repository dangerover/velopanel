package api

import (
	"encoding/json"
	"testing"
	"velopanel/internal/driver"
)

func dashboardServices(f *fixture) map[string]driver.ServiceInfo {
	f.Helper()
	var response struct{ Metrics driver.SystemMetrics }
	if err := json.Unmarshal([]byte(f.call(200, "/api/system/metrics", "")), &response); err != nil {
		f.Fatal(err)
	}
	result := map[string]driver.ServiceInfo{}
	for _, svc := range response.Metrics.Services {
		if _, exists := result[svc.Name]; exists {
			f.Fatalf("duplicate unit %s", svc.Name)
		}
		if svc.Active != (svc.Status == "active") {
			f.Fatalf("inconsistent state %+v", svc)
		}
		result[svc.Name] = svc
	}
	return result
}

func TestServiceControlsAndDashboard(t *testing.T) {
	f := setup(t)
	for _, tc := range []struct{ path, unit, restart, body string }{
		{"cache", "redis-server", "redis-server", `{"service":"redis","action":"stop"}`},
		{"cache", "memcached", "memcached", `{"service":"memcached","action":"stop"}`},
		{"dns", "named", "bind9", `{"action":"stop"}`},
		{"postgres", "postgresql", "postgresql", `{"action":"stop"}`},
		{"mail", "postfix", "postfix", `{"action":"stop"}`},
	} {
		if !dashboardServices(f)[tc.unit].Active {
			t.Fatalf("%s missing or stopped", tc.unit)
		}
		f.call(200, "/api/"+tc.path+"/control", tc.body)
		if dashboardServices(f)[tc.unit].Status != "inactive" {
			t.Fatalf("%s should be stopped", tc.unit)
		}
		f.call(200, "/api/system/services/"+tc.restart+"/restart", "{}")
		if !dashboardServices(f)[tc.unit].Active {
			t.Fatalf("%s should be running", tc.unit)
		}
	}
	cache, _ := f.driver.GetCacheStatus()
	db, _ := f.driver.GetPostgresStatus()
	dns, _ := f.driver.GetDNSStatus()
	mail, _ := f.driver.GetMailStatus()
	if !cache.Redis.Active || !cache.Memcached.Active || !db.Active || !dns.Active || !mail.PostfixActive || mail.DovecotActive || mail.OpenDKIMActive {
		t.Fatal("detail views disagree with service controls")
	}
	f.call(400, "/api/system/services/not-a-panel-service/restart", "{}")
	f.call(400, "/api/system/services/php0.0-fpm/restart", "{}")
	f.call(400, "/api/system/services/lsws/restart", "{}")
}

func TestWebEngineSelectionAndRuntime(t *testing.T) {
	f := setup(t)
	if !dashboardServices(f)["openlitespeed"].Unselected {
		t.Fatal("OpenLiteSpeed should be on standby")
	}
	f.call(409, "/api/openlitespeed/control", `{"action":"start"}`)
	f.call(400, "/api/system/services/openlitespeed/restart", "{}")
	f.call(200, "/api/webserver/switch", `{"engine":"openlitespeed"}`)
	f.call(400, "/api/system/services/nginx/restart", "{}")
	f.call(200, "/api/openlitespeed/control", `{"action":"stop"}`)
	services := dashboardServices(f)
	if services["openlitespeed"].Unselected || services["openlitespeed"].Active || !services["nginx"].Unselected {
		t.Fatal("stopping the selected engine must not change the selection")
	}
	f.call(200, "/api/system/services/openlitespeed/restart", "{}")
	var detail struct {
		LiteSpeed     driver.LiteSpeedStatus
		OpenLiteSpeed driver.OpenLiteSpeedStatus
	}
	if err := json.Unmarshal([]byte(f.call(200, "/api/litespeed/status", "")), &detail); err != nil {
		t.Fatal(err)
	}
	if !detail.OpenLiteSpeed.Active || detail.LiteSpeed.NginxStatus != "inactive" || !dashboardServices(f)["openlitespeed"].Active {
		t.Fatal("engine status mismatch")
	}
	f.webMu.Lock()
	defer f.webMu.Unlock()
	f.call(409, "/api/webserver/switch", `{"engine":"nginx"}`)
	f.call(409, "/api/system/services/openlitespeed/restart", "{}")
}

func TestSelectedEngineAlerts(t *testing.T) {
	for engine, unit := range map[string]string{"nginx": "nginx", "litespeed": "lsws", "openlitespeed": "openlitespeed"} {
		metrics := &driver.SystemMetrics{WebEngine: engine}
		alerts := map[string]string{}
		checkServiceAlerts(alerts, metrics)
		if alerts[unit] == "" {
			t.Fatal("missing engine not reported", engine)
		}
		for _, name := range []string{"nginx", "lsws", "openlitespeed", "mariadb"} {
			metrics.Services = append(metrics.Services, driver.ServiceInfo{Name: name, Label: name, Status: "inactive"})
		}
		alerts = map[string]string{}
		checkServiceAlerts(alerts, metrics)
		if len(alerts) != 2 || alerts[unit] == "" || alerts["mariadb"] == "" {
			t.Fatalf("%s: %v", engine, alerts)
		}
		for i := range metrics.Services {
			metrics.Services[i].Status = "active"
			metrics.Services[i].Active = true
		}
		alerts = map[string]string{}
		checkServiceAlerts(alerts, metrics)
		if len(alerts) != 0 {
			t.Fatal(alerts)
		}
	}
}
