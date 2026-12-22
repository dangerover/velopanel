package driver

import (
	"strings"
	"testing"
	"velopanel/internal/store"
)

func TestSitePool(t *testing.T) {
	site := store.Site{ID: "first", Domain: "alpha.example", PHPVersion: "8.5", Preset: "php", Isolated: true}
	user := RuntimeUser(&site)
	if user == TenantName("second") || user == "www-data" {
		t.Fatal("shared identity")
	}
	for _, cfg := range []string{tenantPool(&site), RenderNginxConfig(&site)} {
		if !strings.Contains(cfg, "/run/"+user+".sock") {
			t.Fatal("socket mismatch")
		}
	}
	if cronIdentity(store.CronJob{SiteID: site.ID, User: "www-data", Isolated: true}) != user {
		t.Fatal("cron identity mismatch")
	}
	site.Isolated = false
	if !strings.Contains(RenderNginxConfig(&site), "/run/php/php8.5-fpm.sock") {
		t.Fatal("existing pool changed")
	}
}
