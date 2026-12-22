package driver

import (
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ufwPortRe = regexp.MustCompile(`^(\d{1,5})(:\d{1,5})?$`)
	ufwRuleRe = regexp.MustCompile(`^\[\s*(\d+)\]\s+(.+?)\s+(ALLOW IN|DENY IN|REJECT IN|LIMIT IN|ALLOW OUT|DENY OUT|ALLOW|DENY|LIMIT|REJECT)\s+(.+)$`)
)

func (d *LinuxDriver) GetSecurityStatus() (*SecurityReport, error) {
	d.mu.RLock()
	running := d.secHardenRunning
	logTxt := d.secHardenLog.String()
	d.mu.RUnlock()

	rep := &SecurityReport{
		FirewallRules:    []FirewallRule{},
		Jails:            []Fail2banJail{},
		Checks:           []SecurityCheck{},
		SSHPort:          "22",
		SSHPasswordAuth:  "yes",
		SSHPermitRoot:    "yes",
		HardeningRunning: running,
		HardeningLog:     logTxt,
	}

	// 1. UFW Firewall
	if _, err := runCmd(3*time.Second, "which", "ufw"); err == nil {
		rep.UFWInstalled = true
		if out, err := runCmd(5*time.Second, "ufw", "status", "numbered"); err == nil {
			if strings.Contains(out, "Status: active") {
				rep.UFWActive = true
			}
			for _, line := range strings.Split(out, "\n") {
				m := ufwRuleRe.FindStringSubmatch(strings.TrimSpace(line))
				if len(m) == 5 {
					idx, _ := strconv.Atoi(m[1])
					rep.FirewallRules = append(rep.FirewallRules, FirewallRule{
						Index:  idx,
						To:     strings.TrimSpace(m[2]),
						Action: strings.TrimSpace(m[3]),
						From:   strings.TrimSpace(m[4]),
					})
				}
			}
		}
	}

	// 2. Fail2ban
	if _, err := runCmd(3*time.Second, "which", "fail2ban-client"); err == nil {
		rep.Fail2banInstalled = true
		if out, err := runCmd(4*time.Second, "systemctl", "is-active", "fail2ban"); err == nil && strings.TrimSpace(out) == "active" {
			rep.Fail2banActive = true
		}
		if rep.Fail2banActive {
			if out, err := runCmd(5*time.Second, "fail2ban-client", "status"); err == nil {
				for _, line := range strings.Split(out, "\n") {
					if strings.Contains(line, "Jail list:") {
						parts := strings.SplitN(line, ":", 2)
						if len(parts) == 2 {
							for _, jn := range strings.Split(parts[1], ",") {
								jn = strings.TrimSpace(jn)
								if jn == "" {
									continue
								}
								jail := Fail2banJail{Name: jn, BannedIPs: []string{}}
								if jOut, err := runCmd(5*time.Second, "fail2ban-client", "status", jn); err == nil {
									for _, jl := range strings.Split(jOut, "\n") {
										jl = strings.TrimSpace(jl)
										if strings.Contains(jl, "Currently failed:") {
											jail.CurrentlyFailed = parseLastInt(jl)
										} else if strings.Contains(jl, "Currently banned:") {
											jail.CurrentlyBanned = parseLastInt(jl)
										} else if strings.Contains(jl, "Total banned:") {
											jail.TotalBanned = parseLastInt(jl)
										} else if strings.Contains(jl, "Banned IP list:") {
											ipPart := strings.SplitN(jl, ":", 2)
											if len(ipPart) == 2 {
												for _, ip := range strings.Fields(ipPart[1]) {
													jail.BannedIPs = append(jail.BannedIPs, ip)
												}
											}
										}
									}
								}
								rep.Jails = append(rep.Jails, jail)
							}
						}
					}
				}
			}
		}
	}

	// 3. SSH Config Audit
	if b, err := os.ReadFile("/etc/ssh/sshd_config"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			l := strings.TrimSpace(line)
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			fields := strings.Fields(l)
			if len(fields) < 2 {
				continue
			}
			switch strings.ToLower(fields[0]) {
			case "port":
				rep.SSHPort = fields[1]
			case "passwordauthentication":
				rep.SSHPasswordAuth = strings.ToLower(fields[1])
			case "permitrootlogin":
				rep.SSHPermitRoot = strings.ToLower(fields[1])
			}
		}
	}

	// 4. Unattended Upgrades & Sysctl Hardening & Initial Creds Hygiene
	if out, err := runCmd(3*time.Second, "systemctl", "is-active", "unattended-upgrades"); err == nil && strings.TrimSpace(out) == "active" {
		rep.UnattendedUpgrades = true
	}
	if _, err := os.Stat("/etc/sysctl.d/99-velopanel-security.conf"); err == nil {
		rep.SysctlHardened = true
	}
	if _, err := os.Stat("/var/lib/velopanel/initial-credentials.txt"); err == nil {
		rep.InitialCredsPresent = true
	}

	// Compute Security Score & Checks
	score := 0
	addCheck := func(id, title, status, detail string, pts int) {
		rep.Checks = append(rep.Checks, SecurityCheck{ID: id, Title: title, Status: status, Detail: detail})
		if status == "ok" {
			score += pts
		} else if status == "warn" {
			score += pts / 2
		}
	}

	if rep.UFWActive {
		addCheck("ufw", "UFW Firewall", "ok", fmt.Sprintf("Active (%d rules)", len(rep.FirewallRules)), 20)
	} else {
		addCheck("ufw", "UFW Firewall", "fail", "UFW firewall is inactive", 20)
	}

	if rep.Fail2banActive && len(rep.Jails) > 0 {
		addCheck("fail2ban", "Fail2ban Intrusion Prevention", "ok", fmt.Sprintf("Active (%d jails)", len(rep.Jails)), 20)
	} else {
		addCheck("fail2ban", "Fail2ban Intrusion Prevention", "fail", "Fail2ban not installed or inactive", 20)
	}

	if rep.SysctlHardened {
		addCheck("sysctl", "Kernel Network Hardening (sysctl)", "ok", "SYN cookies, RP filter, ICMP redirect block active", 15)
	} else {
		addCheck("sysctl", "Kernel Network Hardening (sysctl)", "warn", "Recommended kernel sysctl protections not applied", 15)
	}

	if rep.UnattendedUpgrades {
		addCheck("unattended", "Automatic OS Security Updates", "ok", "unattended-upgrades is active", 15)
	} else {
		addCheck("unattended", "Automatic OS Security Updates", "warn", "unattended-upgrades is not enabled", 15)
	}

	// BIND9 security check (if installed)
	if d.isBINDInstalled() {
		if b, err := os.ReadFile(bindOptions); err == nil && strings.Contains(string(b), "recursion no") && strings.Contains(string(b), "rate-limit") {
			addCheck("bind9", "BIND9 Anti-Amplification & No Recursion", "ok", "recursion no + response rate-limiting active", 10)
		} else {
			addCheck("bind9", "BIND9 Anti-Amplification & No Recursion", "warn", "Review /etc/bind/named.conf.options", 10)
		}
	} else {
		addCheck("bind9", "DNS Attack Surface", "ok", "BIND9 not exposed (install via DNS Manager if needed)", 10)
	}

	// VeloPanel HTTP Hardening (always active in this build)
	addCheck("panel_http", "VeloPanel Auth & HTTP Hardening", "ok", "CSP, CSRF origin guard, brute-force lockout (8 fails/10m), bcrypt & session invalidation active", 10)

	// SSH & Credentials check
	if rep.SSHPasswordAuth == "no" || rep.SSHPermitRoot == "prohibit-password" || rep.SSHPermitRoot == "no" {
		addCheck("ssh", "SSH Access Hardening", "ok", fmt.Sprintf("Port %s, PasswordAuth=%s, PermitRoot=%s", rep.SSHPort, rep.SSHPasswordAuth, rep.SSHPermitRoot), 10)
	} else {
		addCheck("ssh", "SSH Access Hardening", "warn", fmt.Sprintf("Port %s, PasswordAuth=%s (SSH key-only auth recommended)", rep.SSHPort, rep.SSHPasswordAuth), 10)
	}

	if score > 100 {
		score = 100
	}
	rep.Score = score
	return rep, nil
}

func parseLastInt(s string) int {
	parts := strings.Split(s, ":")
	if len(parts) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	return n
}

func (d *LinuxDriver) AddFirewallRule(port, proto, action, fromIP string) error {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "allow", "deny", "limit":
	default:
		return errors.New("action must be allow, deny, or limit")
	}

	port = strings.TrimSpace(port)
	proto = strings.ToLower(strings.TrimSpace(proto))
	fromIP = strings.TrimSpace(fromIP)

	if fromIP != "" {
		if net.ParseIP(fromIP) == nil {
			if _, _, err := net.ParseCIDR(fromIP); err != nil {
				return fmt.Errorf("invalid IP or CIDR: %q", fromIP)
			}
		}
		if fromIP == "127.0.0.1" || fromIP == "::1" {
			return errors.New("cannot apply deny rule to localhost")
		}
	}

	// Lockout protection for SSH (22) and VeloPanel (8080)
	if action == "deny" && fromIP == "" && (port == "22" || port == "8080") {
		return fmt.Errorf("lockout protection: denying global port %s is blocked", port)
	}

	var args []string
	if fromIP != "" && port == "" {
		args = []string{"insert", "1", action, "from", fromIP, "to", "any"}
	} else {
		if !ufwPortRe.MatchString(port) {
			return fmt.Errorf("invalid port or range (e.g. 8082 or 30000:30500): %q", port)
		}
		if proto != "" && proto != "any" && proto != "tcp" && proto != "udp" {
			return errors.New("protocol must be tcp, udp, or any")
		}
		if fromIP != "" {
			args = []string{action, "from", fromIP, "to", "any", "port", port}
			if proto == "tcp" || proto == "udp" {
				args = append(args, "proto", proto)
			}
		} else {
			spec := port
			if proto == "tcp" || proto == "udp" {
				spec = port + "/" + proto
			}
			args = []string{action, spec}
		}
	}

	if out, err := runCmd(10*time.Second, "ufw", args...); err != nil {
		return fmt.Errorf("ufw error: %s", out)
	}
	return nil
}

func (d *LinuxDriver) DeleteFirewallRule(index int) error {
	if index < 1 || index > 500 {
		return errors.New("invalid rule index")
	}
	// Check rule first to prevent SSH / Panel accidental lockout
	rep, err := d.GetSecurityStatus()
	if err == nil {
		for _, r := range rep.FirewallRules {
			if r.Index == index {
				if (strings.HasPrefix(r.To, "22/") || r.To == "22" || r.To == "OpenSSH" || strings.HasPrefix(r.To, "8080/")) && strings.HasPrefix(r.Action, "ALLOW") {
					return fmt.Errorf("lockout protection: refusing to delete critical ALLOW rule [%d] (%s)", index, r.To)
				}
			}
		}
	}
	if out, err := runCmd(10*time.Second, "ufw", "--force", "delete", strconv.Itoa(index)); err != nil {
		return fmt.Errorf("ufw delete failed: %s", out)
	}
	return nil
}

func (d *LinuxDriver) BanIP(ip, jail string) error {
	ip = strings.TrimSpace(ip)
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return fmt.Errorf("invalid IP address: %q", ip)
	}
	if parsed.IsLoopback() {
		return errors.New("cannot ban loopback address")
	}
	jail = strings.TrimSpace(jail)
	if jail == "" || jail == "ufw" {
		if out, err := runCmd(10*time.Second, "ufw", "insert", "1", "deny", "from", ip, "to", "any"); err != nil {
			return fmt.Errorf("ufw ban failed: %s", out)
		}
		return nil
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_\-]{2,32}$`).MatchString(jail) {
		return errors.New("invalid fail2ban jail name")
	}
	if out, err := runCmd(10*time.Second, "fail2ban-client", "set", jail, "banip", ip); err != nil {
		return fmt.Errorf("fail2ban ban failed: %s", out)
	}
	return nil
}

func (d *LinuxDriver) UnbanIP(ip, jail string) error {
	ip = strings.TrimSpace(ip)
	if net.ParseIP(ip) == nil {
		return fmt.Errorf("invalid IP address: %q", ip)
	}
	jail = strings.TrimSpace(jail)
	if jail == "" || !regexp.MustCompile(`^[a-zA-Z0-9_\-]{2,32}$`).MatchString(jail) {
		return errors.New("invalid fail2ban jail name")
	}
	if out, err := runCmd(10*time.Second, "fail2ban-client", "set", jail, "unbanip", ip); err != nil {
		return fmt.Errorf("fail2ban unban failed: %s", out)
	}
	return nil
}

func (d *LinuxDriver) appendSecLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.secHardenLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.secHardenLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) ApplySecurityHardening() (string, error) {
	d.mu.Lock()
	if d.secHardenRunning {
		d.mu.Unlock()
		return "", errors.New("security hardening is already running")
	}
	d.secHardenRunning = true
	d.secHardenLog.Reset()
	d.mu.Unlock()

	defer func() {
		d.mu.Lock()
		d.secHardenRunning = false
		d.mu.Unlock()
	}()

	d.appendSecLog("=== [1/4] Installing & configuring Fail2ban + Unattended Upgrades ===")
	script := `set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y fail2ban unattended-upgrades

cat >/etc/fail2ban/jail.d/velopanel.local <<'JAIL'
[DEFAULT]
bantime = 1h
findtime = 10m
maxretry = 5
banaction = ufw
backend = systemd

[sshd]
enabled = true
port = ssh
maxretry = 5
bantime = 2h

[pure-ftpd]
enabled = true
port = ftp,ftp-data,ftps,ftps-data
maxretry = 6
bantime = 1h
JAIL

systemctl enable fail2ban
systemctl restart fail2ban

# Enable automatic OS security updates
cat >/etc/apt/apt.conf.d/20auto-upgrades <<'AUTOUP'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
AUTOUP
systemctl enable unattended-upgrades 2>/dev/null || true
systemctl restart unattended-upgrades 2>/dev/null || true

# Kernel network & memory hardening (sysctl)
cat >/etc/sysctl.d/99-velopanel-security.conf <<'SYSCTL'
net.ipv4.tcp_syncookies = 1
net.ipv4.conf.all.rp_filter = 1
net.ipv4.conf.default.rp_filter = 1
net.ipv4.conf.all.accept_redirects = 0
net.ipv4.conf.default.accept_redirects = 0
net.ipv4.conf.all.send_redirects = 0
net.ipv4.conf.default.send_redirects = 0
net.ipv4.conf.all.accept_source_route = 0
net.ipv4.icmp_echo_ignore_broadcasts = 1
net.ipv4.icmp_ignore_bogus_error_responses = 1
kernel.kptr_restrict = 1
kernel.dmesg_restrict = 1
SYSCTL
sysctl --system >/dev/null 2>&1 || true

# Tighten VeloPanel sensitive state file permissions
chmod 750 /var/lib/velopanel 2>/dev/null || true
chmod 600 /var/lib/velopanel/state.json /var/lib/velopanel/session.secret /var/lib/velopanel/initial-credentials.txt 2>/dev/null || true

# Ensure UFW is active with safe defaults (never lock out SSH 22, Admin 8080/8443 or Hosting Panel 2082/2083)
ufw default deny incoming || true
ufw default allow outgoing || true
ufw allow 22/tcp || true
ufw allow 8080/tcp || true
ufw allow 8443/tcp || true
ufw allow 2082/tcp || true
ufw allow 2083/tcp || true
ufw --force enable || true

echo "Fail2ban status:"
fail2ban-client status || true
`
	out, err := runBashWithLog(4*time.Minute, script)
	d.appendSecLog(tailString(out, 3000))
	if err != nil {
		d.appendSecLog("HARDENING ERROR: " + err.Error())
		return d.secHardenLog.String(), err
	}
	d.appendSecLog("=== Security hardening completed successfully! ===")
	return d.secHardenLog.String(), nil
}
