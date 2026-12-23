package driver

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"velopanel/internal/store"
)

func TenantName(id string) string { return fmt.Sprintf("vp_%x", sha256.Sum256([]byte(id)))[:19] }
func RuntimeUser(site *store.Site) string {
	if site.Isolated {
		return TenantName(site.ID)
	}
	return "www-data"
}
func tenantCommand(name string, args ...string) error {
	msg, err := runCmd(60*time.Second, name, args...)
	if err != nil {
		return fmt.Errorf("%s: %w %s", name, err, msg)
	}
	return nil
}
func ensureTenant(site *store.Site) error {
	if !site.Isolated {
		return nil
	}
	name := RuntimeUser(site)
	if _, err := user.Lookup(name); err != nil {
		if err = tenantCommand("useradd", "-U", "-M", "-d", site.RootDir, "-s", "/usr/sbin/nologin", name); err != nil {
			return err
		}
	}
	account, err := user.Lookup(name)
	if err != nil || account.HomeDir != site.RootDir || account.Uid == "0" {
		return errors.New("unexpected site account")
	}
	return nil
}
func tenantPool(site *store.Site) string {
	u := RuntimeUser(site)
	return fmt.Sprintf(`[global]
daemonize = no
error_log = /var/log/%[1]s-fpm.log
[%[1]s]
user = %[1]s
group = %[1]s
listen = /run/%[1]s.sock
listen.owner = www-data
listen.group = www-data
listen.mode = 0660
pm = ondemand
pm.max_children = 10
pm.process_idle_timeout = 15s
pm.max_requests = 500
clear_env = yes
security.limit_extensions = .php
`, u)
}
func fpmUnit(site *store.Site) string { return "velopanel-" + RuntimeUser(site) + ".service" }
func ensurePool(site *store.Site) error {
	if !site.Isolated || site.PHPVersion == "none" || site.Preset == "static" || site.Preset == "nodejs" {
		return nil
	}
	if err := ValidatePHPVersion(site.PHPVersion); err != nil {
		return err
	}
	u := RuntimeUser(site)
	bin := "/usr/sbin/php-fpm" + site.PHPVersion
	if _, err := os.Stat(bin); err != nil {
		return err
	}
	dir := "/etc/velopanel/pools"
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	conf := filepath.Join(dir, u+".conf")
	if err := os.WriteFile(conf, []byte(tenantPool(site)), 0640); err != nil {
		return err
	}
	if err := tenantCommand(bin, "-t", "-y", conf); err != nil {
		return err
	}
	unit := fmt.Sprintf(`[Unit]
Description=VeloPanel isolated pool %s
After=network.target
[Service]
ExecStart=%s -F -y %s
Restart=on-failure
PrivateTmp=true
NoNewPrivileges=true
[Install]
WantedBy=multi-user.target
`, u, bin, conf)
	path := filepath.Join("/etc/systemd/system", fpmUnit(site))
	old, _ := os.ReadFile(path)
	if string(old) == unit {
		return tenantCommand("systemctl", "enable", "--now", fpmUnit(site))
	}
	if err := os.WriteFile(path, []byte(unit), 0644); err != nil {
		return err
	}
	if err := tenantCommand("systemctl", "daemon-reload"); err != nil {
		return err
	}
	if err := tenantCommand("systemctl", "enable", fpmUnit(site)); err != nil {
		return err
	}
	return tenantCommand("systemctl", "restart", fpmUnit(site))
}
func ApplyLimits(site store.Site, cpu, ram, disk, inodes int64) error {
	if !site.Isolated {
		return errors.New("isolate site first")
	}
	cpuLimit, memLimit := "", "infinity"
	if cpu > 0 {
		cpuLimit = strconv.FormatInt(cpu, 10) + "%"
	}
	if ram > 0 {
		if ram < 32 {
			return errors.New("RAM minimum 32 MB")
		}
		memLimit = strconv.FormatInt(ram, 10) + "M"
	}
	u := RuntimeUser(&site)
	if site.Preset != "static" {
		unit := fpmUnit(&site)
		if site.Preset == "nodejs" {
			unit = NodeServiceName(site.Domain)
		}
		if err := tenantCommand("systemctl", "set-property", unit, "CPUQuota="+cpuLimit, "MemoryMax="+memLimit); err != nil {
			return err
		}
	}
	if mount := os.Getenv("VP_QUOTA_MOUNT"); mount != "" {
		actual, err := runCmd(5*time.Second, "findmnt", "-n", "-o", "TARGET", "-T", site.RootDir)
		if err != nil || strings.TrimSpace(actual) != mount {
			return errors.New("quota mount mismatch")
		}
		return tenantCommand("setquota", "-u", u, "0", fmt.Sprint(disk*1024), "0", fmt.Sprint(inodes), mount)
	}
	if disk > 0 || inodes > 0 {
		return errors.New("service limits applied; filesystem limits require VP_QUOTA_MOUNT and user quotas")
	}
	return nil
}
func cronIdentity(job store.CronJob) string {
	if job.User == "www-data" && job.Isolated && job.SiteID != "" {
		return TenantName(job.SiteID)
	}
	return job.User
}

func TrafficMarker(siteID string) string { return "/run/velopanel-traffic/" + TenantName(siteID) }
func ApplyTrafficLimit(siteID string, blocked bool) error {
	path := TrafficMarker(siteID)
	if !blocked {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("quota"), 0644)
}
