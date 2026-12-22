package driver

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"velopanel/internal/store"
)

func (d *LinuxDriver) isPostfixInstalled() bool {
	_, err := exec.LookPath("postconf")
	return err == nil
}

func (d *LinuxDriver) isDovecotInstalled() bool {
	_, err := exec.LookPath("dovecot")
	return err == nil
}

func (d *LinuxDriver) isOpenDKIMInstalled() bool {
	_, err := exec.LookPath("opendkim")
	return err == nil
}

func (d *LinuxDriver) GetMailStatus() (*MailStatus, error) {
	d.mu.RLock()
	instRun := d.mailInstallRunning
	instLog := d.mailInstallLog.String()
	hCfg := d.hostnameCfg
	d.mu.RUnlock()

	mailHost := strings.TrimSpace(hCfg.Domain)
	if mailHost == "" {
		if b, err := os.ReadFile("/etc/mailname"); err == nil {
			mailHost = strings.TrimSpace(string(b))
		}
	}
	if mailHost == "" {
		mailHost, _ = os.Hostname()
	}

	st := &MailStatus{
		PostfixInstalled:  d.isPostfixInstalled(),
		DovecotInstalled:  d.isDovecotInstalled(),
		OpenDKIMInstalled: d.isOpenDKIMInstalled(),
		MailHostname:      mailHost,
		ServerIP:          d.GetServerPublicIP(),
		InstallRunning:    instRun,
		InstallLog:        instLog,
	}
	st.Installed = st.PostfixInstalled && st.DovecotInstalled

	if st.PostfixInstalled {
		if out, err := runCmd(3*time.Second, "postconf", "-h", "mail_version"); err == nil {
			st.PostfixVersion = strings.TrimSpace(out)
		}
		if act, err := runCmd(3*time.Second, "systemctl", "is-active", "postfix"); err == nil && strings.TrimSpace(act) == "active" {
			st.PostfixActive = true
		}
		if certOut, err := runCmd(3*time.Second, "postconf", "-h", "smtpd_tls_cert_file"); err == nil && strings.TrimSpace(certOut) != "" {
			if _, err := os.Stat(strings.TrimSpace(certOut)); err == nil {
				st.TLSEnabled = true
			}
		}
		if qOut, err := runCmd(4*time.Second, "postqueue", "-p"); err == nil {
			if !strings.Contains(qOut, "Mail queue is empty") {
				re := regexp.MustCompile(`in (\d+) Request`)
				if m := re.FindStringSubmatch(qOut); len(m) > 1 {
					fmt.Sscanf(m[1], "%d", &st.QueueCount)
				}
			}
		}
	}

	if st.DovecotInstalled {
		if out, err := runCmd(3*time.Second, "dovecot", "--version"); err == nil {
			st.DovecotVersion = strings.TrimSpace(strings.Fields(out)[0])
		}
		if act, err := runCmd(3*time.Second, "systemctl", "is-active", "dovecot"); err == nil && strings.TrimSpace(act) == "active" {
			st.DovecotActive = true
		}
	}

	if st.OpenDKIMInstalled {
		if act, err := runCmd(3*time.Second, "systemctl", "is-active", "opendkim"); err == nil && strings.TrimSpace(act) == "active" {
			st.OpenDKIMActive = true
		}
	}

	if _, err := os.Stat("/etc/fail2ban/jail.d/velopanel-mail.conf"); err == nil {
		st.Fail2banMailJails = true
	}

	return st, nil
}

func (d *LinuxDriver) appendMailLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mailInstallLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.mailInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) mailTLSCertPaths() (string, string) {
	d.mu.RLock()
	hCfg := d.hostnameCfg
	d.mu.RUnlock()
	if hCfg.Domain != "" && hCfg.SSLEnabled {
		c := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", hCfg.Domain)
		k := fmt.Sprintf("/etc/letsencrypt/live/%s/privkey.pem", hCfg.Domain)
		if _, err1 := os.Stat(c); err1 == nil {
			if _, err2 := os.Stat(k); err2 == nil {
				return c, k
			}
		}
	}
	_ = d.ensureDefaultVHostAssets()
	return "/etc/velopanel/ssl/default.crt", "/etc/velopanel/ssl/default.key"
}

func (d *LinuxDriver) InstallMailServer(mailHostname string) error {
	mailHostname = strings.ToLower(strings.TrimSpace(mailHostname))
	if mailHostname == "" {
		d.mu.RLock()
		mailHostname = d.hostnameCfg.Domain
		d.mu.RUnlock()
	}
	if mailHostname == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			mailHostname = h
		} else {
			mailHostname = "mail.localhost"
		}
	}
	if strings.ContainsAny(mailHostname, " \t\r\n;'\"$`\\") {
		return errors.New("gecersiz mail hostname")
	}

	d.mu.Lock()
	if d.mailInstallRunning {
		d.mu.Unlock()
		return errors.New("Email sunucusu kurulumu zaten devam ediyor")
	}
	d.mailInstallRunning = true
	d.mailInstallLog.Reset()
	d.mu.Unlock()

	certFile, keyFile := d.mailTLSCertPaths()

	go func() {
		defer func() {
			d.mu.Lock()
			d.mailInstallRunning = false
			d.mu.Unlock()
		}()

		d.appendMailLog("=== [1/4] Postfix, Dovecot (IMAP/POP3) ve OpenDKIM kuruluyor ===")
		script := fmt.Sprintf(`set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
MAIL_HOST=%q
TLS_CERT=%q
TLS_KEY=%q

echo "postfix postfix/mailname string ${MAIL_HOST}" | debconf-set-selections
echo "postfix postfix/main_mailer_type string 'Internet Site'" | debconf-set-selections

apt-get update -qq
apt-get install -y postfix dovecot-core dovecot-imapd dovecot-pop3d opendkim opendkim-tools mailutils

echo "=== [2/4] vmail kullanicisi ve Dovecot yapilandiriliyor ==="
if ! getent group vmail >/dev/null; then
  groupadd -g 5000 vmail
fi
if ! id -u vmail >/dev/null 2>&1; then
  useradd -g vmail -u 5000 vmail -d /var/vmail -m -s /usr/sbin/nologin
fi
mkdir -p /var/vmail
chown -R vmail:vmail /var/vmail
chmod 750 /var/vmail

touch /etc/dovecot/users
chown root:dovecot /etc/dovecot/users
chmod 640 /etc/dovecot/users

cat >/etc/dovecot/conf.d/99-velopanel.conf <<EOF
# Managed by VeloPanel — Virtual Mailboxes, TLS & Postfix SASL Auth
protocols = imap pop3
mail_location = maildir:/var/vmail/%%d/%%n/Maildir
mail_privileged_group = vmail
first_valid_uid = 5000
last_valid_uid = 5000

auth_mechanisms = plain login
disable_plaintext_auth = no

passdb {
  driver = passwd-file
  args = scheme=SHA512-CRYPT username_format=%%u /etc/dovecot/users
}

userdb {
  driver = static
  args = uid=vmail gid=vmail home=/var/vmail/%%d/%%n
}

ssl = yes
ssl_cert = <${TLS_CERT}
ssl_key = <${TLS_KEY}
ssl_min_protocol = TLSv1.2

service auth {
  unix_listener /var/spool/postfix/private/auth {
    mode = 0660
    user = postfix
    group = postfix
  }
}

namespace inbox {
  inbox = yes
  mailbox Drafts {
    auto = subscribe
    special_use = \Drafts
  }
  mailbox Junk {
    auto = subscribe
    special_use = \Junk
  }
  mailbox Sent {
    auto = subscribe
    special_use = \Sent
  }
  mailbox Trash {
    auto = subscribe
    special_use = \Trash
  }
}
EOF

echo "=== [3/4] Postfix (SMTP/SMTPS/Submission) ve OpenDKIM yapilandiriliyor ==="
echo "${MAIL_HOST}" > /etc/mailname
touch /etc/postfix/vdomains /etc/postfix/vmailbox /etc/postfix/virtual
postmap /etc/postfix/vdomains
postmap /etc/postfix/vmailbox
postmap /etc/postfix/virtual

postconf -e "myhostname = ${MAIL_HOST}"
postconf -e "myorigin = /etc/mailname"
postconf -e "mydestination = localhost"
postconf -e "inet_interfaces = all"
postconf -e "inet_protocols = ipv4"
postconf -e "home_mailbox = Maildir/"
postconf -e "virtual_mailbox_domains = hash:/etc/postfix/vdomains"
postconf -e "virtual_mailbox_base = /var/vmail"
postconf -e "virtual_mailbox_maps = hash:/etc/postfix/vmailbox"
postconf -e "virtual_alias_maps = hash:/etc/postfix/virtual"
postconf -e "virtual_minimum_uid = 100"
postconf -e "virtual_uid_maps = static:5000"
postconf -e "virtual_gid_maps = static:5000"
postconf -e "smtpd_tls_cert_file = ${TLS_CERT}"
postconf -e "smtpd_tls_key_file = ${TLS_KEY}"
postconf -e "smtpd_tls_security_level = may"
postconf -e "smtp_tls_security_level = may"
postconf -e "smtpd_sasl_type = dovecot"
postconf -e "smtpd_sasl_path = private/auth"
postconf -e "smtpd_sasl_auth_enable = yes"
postconf -e "smtpd_recipient_restrictions = permit_sasl_authenticated, permit_mynetworks, reject_unauth_destination"
postconf -e "message_size_limit = 52428800"
postconf -e "milter_protocol = 6"
postconf -e "milter_default_action = accept"
postconf -e "smtpd_milters = inet:127.0.0.1:8891"
postconf -e "non_smtpd_milters = inet:127.0.0.1:8891"

# Enable Submission (587) and SMTPS (465) in master.cf cleanly
postconf -M submission/inet="submission inet n - y - - smtpd"
postconf -P "submission/inet/syslog_name=postfix/submission"
postconf -P "submission/inet/smtpd_tls_security_level=encrypt"
postconf -P "submission/inet/smtpd_sasl_auth_enable=yes"
postconf -P "submission/inet/smtpd_client_restrictions=permit_sasl_authenticated,reject"

postconf -M submissions/inet="submissions inet n - y - - smtpd"
postconf -P "submissions/inet/syslog_name=postfix/submissions"
postconf -P "submissions/inet/smtpd_tls_wrappermode=yes"
postconf -P "submissions/inet/smtpd_sasl_auth_enable=yes"
postconf -P "submissions/inet/smtpd_client_restrictions=permit_sasl_authenticated,reject"

# OpenDKIM configuration
mkdir -p /etc/opendkim/keys /run/opendkim
touch /etc/opendkim/KeyTable /etc/opendkim/SigningTable
cat >/etc/opendkim/TrustedHosts <<EOF
127.0.0.1
localhost
::1
EOF
cat >/etc/opendkim.conf <<EOF
Syslog                  yes
SyslogSuccess           yes
LogWhy                  yes
UMask                   007
Mode                    sv
Canonicalization        relaxed/simple
SubDomains              no
AutoRestart             yes
AutoRestartRate         10/1M
Background              yes
DNSTimeout              5
SignatureAlgorithm      rsa-sha256
Socket                  inet:8891@localhost
PidFile                 /run/opendkim/opendkim.pid
UserID                  opendkim
KeyTable                refile:/etc/opendkim/KeyTable
SigningTable            refile:/etc/opendkim/SigningTable
ExternalIgnoreList      /etc/opendkim/TrustedHosts
InternalHosts           /etc/opendkim/TrustedHosts
EOF
chown -R opendkim:opendkim /etc/opendkim /run/opendkim
chmod 750 /etc/opendkim /etc/opendkim/keys

echo "=== [4/4] UFW portlari, Fail2ban mail korumalari ve servisler aktif ediliyor ==="
if command -v ufw >/dev/null 2>&1; then
  for p in 25 587 465 143 993 110 995; do
    ufw allow ${p}/tcp >/dev/null 2>&1 || true
  done
fi

if [ -d /etc/fail2ban/jail.d ]; then
  cat >/etc/fail2ban/jail.d/velopanel-mail.conf <<EOF
[postfix]
enabled = true
backend = systemd
maxretry = 5
bantime = 3600

[postfix-sasl]
enabled = true
backend = systemd
maxretry = 5
bantime = 3600

[dovecot]
enabled = true
backend = systemd
maxretry = 5
bantime = 3600
EOF
  systemctl is-active --quiet fail2ban && systemctl reload-or-restart fail2ban || true
fi

systemctl enable --now opendkim dovecot postfix
systemctl restart opendkim dovecot postfix
systemctl is-active postfix dovecot opendkim
echo "=== Email Sunucusu (Postfix + Dovecot + OpenDKIM) basariyla kuruldu! ==="
`, mailHostname, certFile, keyFile)

		out, err := runBashWithLog(10*time.Minute, script)
		d.appendMailLog(tailString(out, 3500))
		if err != nil {
			d.appendMailLog("HATA (Email): " + err.Error())
		}
	}()

	return nil
}

func (d *LinuxDriver) ControlMailServer(action string) error {
	if !d.isPostfixInstalled() || !d.isDovecotInstalled() {
		return errors.New("Email sunucusu henuz kurulu degil")
	}
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "flush_queue":
		_, err := runCmd(15*time.Second, "postqueue", "-f")
		return err
	case "start", "stop", "restart":
		var errs []string
		for _, svc := range []string{"opendkim", "dovecot", "postfix"} {
			if _, err := runCmd(20*time.Second, "systemctl", action, svc); err != nil {
				errs = append(errs, svc+": "+err.Error())
			}
		}
		if len(errs) > 0 {
			return errors.New(strings.Join(errs, "; "))
		}
		return nil
	default:
		return fmt.Errorf("gecersiz islem: %s", action)
	}
}

func (d *LinuxDriver) HashDovecotPassword(plain string) (string, error) {
	if len(plain) < 6 || len(plain) > 128 {
		return "", errors.New("e-posta sifresi 6 ile 128 karakter arasinda olmalidir")
	}
	if strings.ContainsAny(plain, "\r\n\x00:") {
		return "", errors.New("e-posta sifresi gecersiz karakter (: veya yeni satir) iceriyor")
	}
	if _, err := exec.LookPath("doveadm"); err == nil {
		cmd := exec.Command("doveadm", "pw", "-s", "SHA512-CRYPT")
		cmd.Stdin = strings.NewReader(plain + "\n" + plain + "\n")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err == nil {
			h := strings.TrimSpace(out.String())
			if h != "" {
				return h, nil
			}
		}
	}
	// Fallback to openssl passwd -6
	cmd := exec.Command("openssl", "passwd", "-6", "-stdin")
	cmd.Stdin = strings.NewReader(plain + "\n")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("sifre hash olusturulamadi: %s", strings.TrimSpace(out.String()))
	}
	return "{SHA512-CRYPT}" + strings.TrimSpace(out.String()), nil
}

func (d *LinuxDriver) ensureDomainDKIMKey(domain string) error {
	if !d.isOpenDKIMInstalled() {
		return nil
	}
	if err := ValidateDomain(domain); err != nil {
		return err
	}
	keyDir := filepath.Join("/etc/opendkim/keys", domain)
	privKey := filepath.Join(keyDir, "default.private")
	if _, err := os.Stat(privKey); err != nil {
		_ = os.MkdirAll(keyDir, 0750)
		if _, err := runCmd(15*time.Second, "opendkim-genkey", "-b", "2048", "-d", domain, "-D", keyDir, "-s", "default", "-v"); err != nil {
			return err
		}
		_, _ = runCmd(5*time.Second, "chown", "-R", "opendkim:opendkim", keyDir)
		_, _ = runCmd(5*time.Second, "chmod", "600", privKey)
	}
	return nil
}

func (d *LinuxDriver) GetDomainDKIM(domain string) (string, error) {
	if err := ValidateDomain(domain); err != nil {
		return "", err
	}
	if err := d.ensureDomainDKIMKey(domain); err != nil {
		return "", err
	}
	txtPath := filepath.Join("/etc/opendkim/keys", domain, "default.txt")
	b, err := os.ReadFile(txtPath)
	if err != nil {
		return "", nil
	}
	// Parse quoted segments inside opendkim-genkey output into single TXT value
	re := regexp.MustCompile(`"([^"]+)"`)
	matches := re.FindAllStringSubmatch(string(b), -1)
	var parts []string
	for _, m := range matches {
		parts = append(parts, m[1])
	}
	return strings.Join(parts, ""), nil
}

func (d *LinuxDriver) SyncMailConfig(accounts []store.MailAccount, aliases []store.MailAlias) error {
	if !d.isPostfixInstalled() || !d.isDovecotInstalled() {
		return nil
	}

	domainsMap := map[string]bool{}
	var vmailboxLines []string
	var dovecotLines []string
	var virtualLines []string

	for _, acc := range accounts {
		dom := strings.ToLower(strings.TrimSpace(acc.Domain))
		if dom == "" || !acc.Active {
			continue
		}
		domainsMap[dom] = true
		vmailboxLines = append(vmailboxLines, fmt.Sprintf("%s %s/%s/Maildir/", acc.Email, dom, acc.LocalPart))
		dovecotLines = append(dovecotLines, fmt.Sprintf("%s:%s:5000:5000::/var/vmail/%s/%s::", acc.Email, acc.PasswordHash, dom, acc.LocalPart))
		maildir := filepath.Join("/var/vmail", dom, acc.LocalPart, "Maildir")
		_ = os.MkdirAll(maildir, 0750)
	}

	for _, al := range aliases {
		dom := strings.ToLower(strings.TrimSpace(al.Domain))
		if dom != "" {
			domainsMap[dom] = true
		}
		virtualLines = append(virtualLines, fmt.Sprintf("%s %s", al.Source, al.Destination))
	}

	var domains []string
	for dom := range domainsMap {
		domains = append(domains, dom)
	}
	sort.Strings(domains)

	var vdomainLines []string
	var keyTableLines []string
	var signTableLines []string
	for _, dom := range domains {
		vdomainLines = append(vdomainLines, fmt.Sprintf("%s OK", dom))
		if d.isOpenDKIMInstalled() {
			if err := d.ensureDomainDKIMKey(dom); err == nil {
				keyTableLines = append(keyTableLines, fmt.Sprintf("default._domainkey.%s %s:default:/etc/opendkim/keys/%s/default.private", dom, dom, dom))
				signTableLines = append(signTableLines, fmt.Sprintf("*@%s default._domainkey.%s", dom, dom))
			}
		}
	}

	if err := os.WriteFile("/etc/postfix/vdomains", []byte(strings.Join(vdomainLines, "\n")+"\n"), 0644); err != nil {
		return err
	}
	if err := os.WriteFile("/etc/postfix/vmailbox", []byte(strings.Join(vmailboxLines, "\n")+"\n"), 0644); err != nil {
		return err
	}
	if err := os.WriteFile("/etc/postfix/virtual", []byte(strings.Join(virtualLines, "\n")+"\n"), 0644); err != nil {
		return err
	}
	if err := os.WriteFile("/etc/dovecot/users", []byte(strings.Join(dovecotLines, "\n")+"\n"), 0640); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "root:dovecot", "/etc/dovecot/users")
	_, _ = runCmd(10*time.Second, "chown", "-R", "vmail:vmail", "/var/vmail")

	_, _ = runCmd(10*time.Second, "postmap", "/etc/postfix/vdomains")
	_, _ = runCmd(10*time.Second, "postmap", "/etc/postfix/vmailbox")
	_, _ = runCmd(10*time.Second, "postmap", "/etc/postfix/virtual")

	if d.isOpenDKIMInstalled() {
		_ = os.WriteFile("/etc/opendkim/KeyTable", []byte(strings.Join(keyTableLines, "\n")+"\n"), 0644)
		_ = os.WriteFile("/etc/opendkim/SigningTable", []byte(strings.Join(signTableLines, "\n")+"\n"), 0644)
		_, _ = runCmd(5*time.Second, "chown", "-R", "opendkim:opendkim", "/etc/opendkim")
		_, _ = runCmd(10*time.Second, "systemctl", "reload-or-restart", "opendkim")
	}

	_, _ = runCmd(10*time.Second, "systemctl", "reload-or-restart", "postfix")
	_, _ = runCmd(10*time.Second, "systemctl", "reload-or-restart", "dovecot")
	return nil
}
