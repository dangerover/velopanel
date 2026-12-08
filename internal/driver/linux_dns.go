package driver

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"velopanel/internal/store"
)

const (
	bindZonesDir   = "/etc/bind/zones"
	bindVPConf     = "/etc/bind/named.conf.velopanel"
	bindLocalConf  = "/etc/bind/named.conf.local"
	bindOptions    = "/etc/bind/named.conf.options"
)

var (
	dnsLabelRe = regexp.MustCompile(`^(@|\*|(\*\.)?[a-zA-Z0-9_]([a-zA-Z0-9_\-]{0,61}[a-zA-Z0-9_])?(\.[a-zA-Z0-9_]([a-zA-Z0-9_\-]{0,61}[a-zA-Z0-9_])?)*\.?)$`)
	dnsHostRe  = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}\.?$`)
	dnsSRVRe   = regexp.MustCompile(`^\d+\s+\d+\s+[a-zA-Z0-9\.\-]+$`)
	dnsCAARe   = regexp.MustCompile(`^\d+\s+(issue|issuewild|iodef)\s+"[^"\r\n;]{1,250}"$`)
)

func ValidateDNSRecord(rec *store.DNSRecord) error {
	rec.Type = strings.ToUpper(strings.TrimSpace(rec.Type))
	rec.Name = strings.TrimSpace(rec.Name)
	rec.Value = strings.TrimSpace(rec.Value)

	if rec.Name == "" {
		rec.Name = "@"
	}
	if strings.ContainsAny(rec.Name, "\r\n;(){}") || !dnsLabelRe.MatchString(rec.Name) {
		return fmt.Errorf("invalid DNS record name: %q", rec.Name)
	}
	if rec.TTL == 0 {
		rec.TTL = 3600
	}
	if rec.TTL < 60 || rec.TTL > 86400 {
		return errors.New("TTL must be between 60 and 86400 seconds")
	}
	if rec.Priority < 0 || rec.Priority > 65535 {
		return errors.New("priority must be between 0 and 65535")
	}
	if rec.Value == "" || strings.ContainsAny(rec.Value, "\r\n") {
		return errors.New("DNS record value cannot be empty or multi-line")
	}

	switch rec.Type {
	case "A":
		ip := net.ParseIP(rec.Value)
		if ip == nil || ip.To4() == nil {
			return fmt.Errorf("A record requires a valid IPv4 address: %q", rec.Value)
		}
		rec.Value = ip.To4().String()
	case "AAAA":
		ip := net.ParseIP(rec.Value)
		if ip == nil || ip.To4() != nil {
			return fmt.Errorf("AAAA record requires a valid IPv6 address: %q", rec.Value)
		}
		rec.Value = ip.String()
	case "CNAME", "NS":
		if strings.ContainsAny(rec.Value, ";(){}") || (!dnsHostRe.MatchString(rec.Value) && rec.Value != "@") {
			return fmt.Errorf("%s record requires a valid hostname: %q", rec.Type, rec.Value)
		}
	case "MX":
		if rec.Priority == 0 {
			rec.Priority = 10
		}
		if strings.ContainsAny(rec.Value, ";(){}") || !dnsHostRe.MatchString(rec.Value) {
			return fmt.Errorf("MX record requires a valid mail server hostname: %q", rec.Value)
		}
	case "TXT":
		if len(rec.Value) > 1024 {
			return errors.New("TXT record value too long (max 1024 chars)")
		}
	case "SRV":
		if !dnsSRVRe.MatchString(rec.Value) {
			return errors.New("SRV record value must be '<weight> <port> <target>' (e.g. 5 5060 sip.example.com.)")
		}
	case "CAA":
		if !dnsCAARe.MatchString(rec.Value) {
			return errors.New(`CAA record value must match '<flags> <tag> "<value>"' (e.g. 0 issue "letsencrypt.org")`)
		}
	default:
		return fmt.Errorf("unsupported DNS record type: %q (allowed: A, AAAA, CNAME, MX, TXT, NS, SRV, CAA)", rec.Type)
	}
	return nil
}

func NextDNSSerial(prev uint32) uint32 {
	todayBase, _ := strconv.ParseUint(time.Now().UTC().Format("20060102")+"01", 10, 32)
	base := uint32(todayBase)
	if prev >= base {
		return prev + 1
	}
	return base
}

func ensureTrailingDot(host, zoneDomain string) string {
	h := strings.TrimSpace(host)
	if h == "" || h == "@" {
		return zoneDomain + "."
	}
	if strings.HasSuffix(h, ".") {
		return h
	}
	if strings.Contains(h, ".") {
		return h + "."
	}
	return h + "." + zoneDomain + "."
}

func formatTXTRecord(val string) string {
	v := strings.TrimSpace(val)
	if strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) && len(v) >= 2 {
		v = v[1 : len(v)-1]
	}
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	// Split into <=250-byte quoted chunks for RFC compliance
	if len(v) <= 250 {
		return `"` + v + `"`
	}
	var chunks []string
	for len(v) > 250 {
		chunks = append(chunks, `"`+v[:250]+`"`)
		v = v[250:]
	}
	if len(v) > 0 {
		chunks = append(chunks, `"`+v+`"`)
	}
	return "( " + strings.Join(chunks, " ") + " )"
}

func RenderBINDZoneFile(z store.DNSZone) string {
	primaryNS := ensureTrailingDot(z.PrimaryNS, z.Domain)
	if z.PrimaryNS == "" {
		primaryNS = "ns1." + z.Domain + "."
	}
	adminEmail := strings.TrimSpace(z.AdminEmail)
	if adminEmail == "" {
		adminEmail = "hostmaster." + z.Domain + "."
	} else {
		adminEmail = strings.ReplaceAll(adminEmail, "@", ".")
		if !strings.HasSuffix(adminEmail, ".") {
			adminEmail += "."
		}
	}
	serial := z.Serial
	if serial == 0 {
		serial = NextDNSSerial(0)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("; Managed by VeloPanel — Authoritative Zone for %s\n", z.Domain))
	b.WriteString("$TTL 3600\n")
	b.WriteString(fmt.Sprintf("@\tIN\tSOA\t%s %s (\n", primaryNS, adminEmail))
	b.WriteString(fmt.Sprintf("\t\t\t%d\t; Serial\n", serial))
	b.WriteString("\t\t\t3600\t\t; Refresh\n")
	b.WriteString("\t\t\t900\t\t; Retry\n")
	b.WriteString("\t\t\t1209600\t\t; Expire\n")
	b.WriteString("\t\t\t300 )\t\t; Negative Cache TTL\n;\n")

	for _, r := range z.Records {
		ttl := r.TTL
		if ttl < 60 {
			ttl = 3600
		}
		name := r.Name
		if name == "" {
			name = "@"
		}
		switch r.Type {
		case "A", "AAAA", "CAA":
			b.WriteString(fmt.Sprintf("%-24s %d\tIN\t%-6s %s\n", name, ttl, r.Type, r.Value))
		case "CNAME", "NS":
			b.WriteString(fmt.Sprintf("%-24s %d\tIN\t%-6s %s\n", name, ttl, r.Type, ensureTrailingDot(r.Value, z.Domain)))
		case "MX":
			prio := r.Priority
			if prio == 0 {
				prio = 10
			}
			b.WriteString(fmt.Sprintf("%-24s %d\tIN\tMX     %d %s\n", name, ttl, prio, ensureTrailingDot(r.Value, z.Domain)))
		case "SRV":
			b.WriteString(fmt.Sprintf("%-24s %d\tIN\tSRV    %d %s\n", name, ttl, r.Priority, r.Value))
		case "TXT":
			b.WriteString(fmt.Sprintf("%-24s %d\tIN\tTXT    %s\n", name, ttl, formatTXTRecord(r.Value)))
		}
	}
	return b.String()
}

func (d *LinuxDriver) isBINDInstalled() bool {
	if _, err := os.Stat("/usr/sbin/named"); err == nil {
		return true
	}
	_, err := runCmd(3*time.Second, "which", "named")
	return err == nil
}

func (d *LinuxDriver) bindServiceName() string {
	if _, err := runCmd(3*time.Second, "systemctl", "cat", "named"); err == nil {
		return "named"
	}
	return "bind9"
}

func (d *LinuxDriver) isBINDActive() bool {
	if !d.isBINDInstalled() {
		return false
	}
	out, err := runCmd(3*time.Second, "systemctl", "is-active", d.bindServiceName())
	return err == nil && strings.TrimSpace(out) == "active"
}

func (d *LinuxDriver) GetDNSStatus() (*DNSStatus, error) {
	d.mu.RLock()
	running := d.dnsInstallRunning
	logTxt := d.dnsInstallLog.String()
	d.mu.RUnlock()

	st := &DNSStatus{
		Installed:      d.isBINDInstalled(),
		Active:         d.isBINDActive(),
		ServerIP:       d.GetServerPublicIP(),
		InstallRunning: running,
		InstallLog:     logTxt,
	}
	if st.Installed {
		if out, err := runCmd(4*time.Second, "named", "-v"); err == nil {
			st.Version = strings.TrimSpace(strings.Split(out, "\n")[0])
		}
	}
	if out, err := runCmd(4*time.Second, "ufw", "status"); err == nil {
		st.Port53Open = strings.Contains(out, "53")
	}
	return st, nil
}

func (d *LinuxDriver) appendDNSLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dnsInstallLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.dnsInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) InstallDNSServer() error {
	d.mu.Lock()
	if d.dnsInstallRunning {
		d.mu.Unlock()
		return errors.New("BIND9 installation is already running")
	}
	d.dnsInstallRunning = true
	d.dnsInstallLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.dnsInstallRunning = false
			d.mu.Unlock()
		}()

		d.appendDNSLog("=== [1/3] Installing BIND9 authoritative DNS server (bind9, bind9utils, dnsutils) ===")
		script := `set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y bind9 bind9utils dnsutils

mkdir -p /etc/bind/zones
chown -R root:bind /etc/bind/zones
chmod 775 /etc/bind/zones

# Hardened authoritative-only options (no open recursion, anti-amplification rate-limit, hidden version)
cat >/etc/bind/named.conf.options <<'OPTS'
options {
    directory "/var/cache/bind";
    listen-on { any; };
    listen-on-v6 { any; };
    recursion no;
    allow-recursion { none; };
    allow-query { any; };
    allow-transfer { none; };
    version "not currently available";
    dnssec-validation auto;
    rate-limit {
        responses-per-second 10;
        window 5;
    };
};
OPTS

touch /etc/bind/named.conf.velopanel
chown root:bind /etc/bind/named.conf.velopanel
chmod 644 /etc/bind/named.conf.velopanel

if ! grep -q 'named.conf.velopanel' /etc/bind/named.conf.local 2>/dev/null; then
  echo 'include "/etc/bind/named.conf.velopanel";' >> /etc/bind/named.conf.local
fi

named-checkconf
systemctl enable named 2>/dev/null || systemctl enable bind9 2>/dev/null || true
systemctl restart named 2>/dev/null || systemctl restart bind9
ufw allow 53/tcp || true
ufw allow 53/udp || true
named -v
`
		if out, err := runBashWithLog(5*time.Minute, script); err != nil {
			d.appendDNSLog("INSTALL ERROR: " + err.Error())
			d.appendDNSLog(tailString(out, 2500))
			return
		} else {
			d.appendDNSLog(tailString(out, 2000))
		}
		d.appendDNSLog("=== [3/3] BIND9 installed, hardened (no open recursion + RRL), and active on port 53! ===")
	}()

	return nil
}

func (d *LinuxDriver) ControlDNSServer(action string) error {
	if !d.isBINDInstalled() {
		return errors.New("BIND9 is not installed yet")
	}
	svc := d.bindServiceName()
	switch action {
	case "start", "stop", "restart", "reload":
		_, err := runCmd(15*time.Second, "systemctl", action, svc)
		return err
	default:
		return fmt.Errorf("invalid DNS service action: %s", action)
	}
}

func (d *LinuxDriver) SyncDNSZones(zones []store.DNSZone) error {
	if !d.isBINDInstalled() {
		return nil
	}
	if err := os.MkdirAll(bindZonesDir, 0775); err != nil {
		return err
	}
	// Ensure include in named.conf.local
	if b, err := os.ReadFile(bindLocalConf); err == nil {
		if !strings.Contains(string(b), "named.conf.velopanel") {
			_ = os.WriteFile(bindLocalConf, append(b, []byte("\ninclude \"/etc/bind/named.conf.velopanel\";\n")...), 0644)
		}
	}

	var conf strings.Builder
	conf.WriteString("// Managed by VeloPanel — Do not edit manually\n")
	activeFiles := make(map[string]bool)

	for _, z := range zones {
		if err := ValidateDomain(z.Domain); err != nil {
			continue
		}
		zoneFile := filepath.Join(bindZonesDir, "db."+z.Domain)
		tmpFile := zoneFile + ".tmp"
		content := RenderBINDZoneFile(z)
		if err := os.WriteFile(tmpFile, []byte(content), 0644); err != nil {
			return err
		}
		if out, err := runCmd(10*time.Second, "named-checkzone", z.Domain, tmpFile); err != nil {
			_ = os.Remove(tmpFile)
			return fmt.Errorf("DNS zone syntax check failed for %s: %s", z.Domain, out)
		}
		if err := os.Rename(tmpFile, zoneFile); err != nil {
			_ = os.Remove(tmpFile)
			return err
		}
		activeFiles["db."+z.Domain] = true
		conf.WriteString(fmt.Sprintf("zone \"%s\" {\n\ttype master;\n\tfile \"%s\";\n\tallow-transfer { none; };\n};\n\n", z.Domain, zoneFile))
	}

	// Clean up removed zone files
	if entries, err := os.ReadDir(bindZonesDir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "db.") && !activeFiles[e.Name()] {
				_ = os.Remove(filepath.Join(bindZonesDir, e.Name()))
			}
		}
	}

	tmpConf := bindVPConf + ".tmp"
	if err := os.WriteFile(tmpConf, []byte(conf.String()), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpConf, bindVPConf); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "-R", "root:bind", bindZonesDir, bindVPConf)

	if out, err := runCmd(10*time.Second, "named-checkconf"); err != nil {
		return fmt.Errorf("BIND9 config check failed: %s", out)
	}

	if d.isBINDActive() {
		if _, err := runCmd(10*time.Second, "rndc", "reload"); err != nil {
			_, err = runCmd(15*time.Second, "systemctl", "reload", d.bindServiceName())
			return err
		}
	}
	return nil
}

func (d *LinuxDriver) LookupDNS(domain, recordType, server string) (string, error) {
	if err := ValidateDomain(domain); err != nil {
		return "", err
	}
	rt := strings.ToUpper(strings.TrimSpace(recordType))
	switch rt {
	case "", "ANY":
		rt = "A"
	case "A", "AAAA", "CNAME", "MX", "TXT", "NS", "SOA", "SRV", "CAA":
	default:
		return "", fmt.Errorf("unsupported lookup type: %q", rt)
	}
	srv := strings.TrimSpace(server)
	if srv == "" {
		srv = "127.0.0.1"
	}
	if net.ParseIP(srv) == nil {
		return "", errors.New("DNS lookup server must be a valid IP (e.g. 127.0.0.1, 1.1.1.1, 8.8.8.8)")
	}
	out, err := runCmd(10*time.Second, "dig", "+time=3", "+tries=1", "+noall", "+answer", "+authority", "+stats", "@"+srv, domain, rt)
	if err != nil {
		return out, err
	}
	return out, nil
}
