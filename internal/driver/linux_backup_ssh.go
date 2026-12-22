package driver

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"velopanel/internal/store"
)

var (
	sshHostRe   = regexp.MustCompile(`^[a-zA-Z0-9._:\-]+$`)
	sshUserRe   = regexp.MustCompile(`^[a-zA-Z0-9._\-]{1,64}$`)
	remoteDirRe = regexp.MustCompile(`^[a-zA-Z0-9._/\-]{1,255}$`)
	prefixRe    = regexp.MustCompile(`^[a-zA-Z0-9._\-]{1,128}$`)
)

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func validateRemoteSSHConfig(cfg store.RemoteSSHBackupConfig) (host string, port int, user, remoteDir string, err error) {
	host = strings.TrimSpace(cfg.Host)
	if host == "" || !sshHostRe.MatchString(host) {
		return "", 0, "", "", errors.New("invalid remote SSH host")
	}
	port = cfg.Port
	if port <= 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return "", 0, "", "", errors.New("invalid remote SSH port (1-65535)")
	}
	user = strings.TrimSpace(cfg.Username)
	if user == "" || !sshUserRe.MatchString(user) {
		return "", 0, "", "", errors.New("invalid remote SSH username")
	}
	remoteDir = strings.TrimSpace(cfg.RemoteDir)
	if remoteDir == "" {
		remoteDir = "/var/backups/velopanel-remote"
	}
	remoteDir = path.Clean(strings.ReplaceAll(remoteDir, "\\", "/"))
	if !remoteDirRe.MatchString(remoteDir) || strings.Contains(remoteDir, "..") || remoteDir == "/" {
		return "", 0, "", "", errors.New("invalid remote directory path (must be a non-root clean path)")
	}
	return host, port, user, remoteDir, nil
}

func dialRemoteSSH(cfg store.RemoteSSHBackupConfig) (*ssh.Client, string, error) {
	host, port, user, remoteDir, err := validateRemoteSSHConfig(cfg)
	if err != nil {
		return nil, "", err
	}

	var authMethods []ssh.AuthMethod
	authType := strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if authType == "key" || (authType == "" && strings.TrimSpace(cfg.PrivateKey) != "") {
		keyData := strings.TrimSpace(cfg.PrivateKey)
		if keyData == "" {
			return nil, "", errors.New("SSH private key is required for key authentication")
		}
		var signer ssh.Signer
		if strings.TrimSpace(cfg.Password) != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(keyData), []byte(cfg.Password))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(keyData))
		}
		if err != nil {
			return nil, "", fmt.Errorf("failed to parse SSH private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	} else {
		pass := cfg.Password
		if pass == "" {
			return nil, "", errors.New("SSH password is required for password authentication")
		}
		authMethods = append(authMethods,
			ssh.Password(pass),
			ssh.KeyboardInteractive(func(u, instruction string, questions []string, echos []bool) ([]string, error) {
				ans := make([]string, len(questions))
				for i := range questions {
					ans[i] = pass
				}
				return ans, nil
			}),
		)
	}

	clientCfg := &ssh.ClientConfig{
		User:            user,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         15 * time.Second,
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := &net.Dialer{
		Timeout:   20 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	rawConn, err := dialer.Dial("tcp", addr)
	if err != nil {
		return nil, "", fmt.Errorf("SSH connection failed (%s): %w", addr, err)
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, clientCfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, "", fmt.Errorf("SSH handshake failed (%s): %w", addr, err)
	}
	client := ssh.NewClient(c, chans, reqs)
	return client, remoteDir, nil
}

func runSSHCommand(client *ssh.Client, cmd string) (string, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var stdout, stderr bytes.Buffer
	sess.Stdout = &stdout
	sess.Stderr = &stderr
	if err := sess.Run(cmd); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return stdout.String(), fmt.Errorf("%w: %s", err, msg)
		}
		return stdout.String(), err
	}
	return strings.TrimSpace(stdout.String()), nil
}

func (d *LinuxDriver) TestRemoteSSHBackup(cfg store.RemoteSSHBackupConfig) (*RemoteSSHTestResult, error) {
	client, remoteDir, err := dialRemoteSSH(cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	// Periodic SSH keepalive so multi-GB uploads do not drop through NAT/firewalls
	stopKA := make(chan struct{})
	defer close(stopKA)
	go func() {
		tk := time.NewTicker(30 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-stopKA:
				return
			case <-tk.C:
				_, _, _ = client.SendRequest("keepalive@openssh.com", true, nil)
			}
		}
	}()

	qDir := shellQuote(remoteDir)
	script := fmt.Sprintf(
		`mkdir -p %s && chmod 700 %s 2>/dev/null || true; echo "HOST=$(hostname)"; echo "FREE=$(df -h %s | tail -n 1 | awk '{print $4}')"; echo "COUNT=$(ls -1 %s/*.tar.gz 2>/dev/null | wc -l)"`,
		qDir, qDir, qDir, qDir,
	)
	out, err := runSSHCommand(client, script)
	if err != nil {
		return nil, fmt.Errorf("remote directory check failed: %w", err)
	}

	res := &RemoteSSHTestResult{
		OK:        true,
		RemoteDir: remoteDir,
		Message:   "Remote SSH connection and target directory verified",
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "HOST=") {
			res.Hostname = strings.TrimPrefix(line, "HOST=")
		} else if strings.HasPrefix(line, "FREE=") {
			res.DiskFree = strings.TrimPrefix(line, "FREE=")
		} else if strings.HasPrefix(line, "COUNT=") {
			res.ExistingFiles, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "COUNT=")))
		}
	}
	return res, nil
}

func (d *LinuxDriver) UploadAndPruneRemoteSSHBackup(cfg store.RemoteSSHBackupConfig, localFilePath, targetPrefix string) (*RemoteSSHUploadResult, error) {
	safeLocal, err := ResolveSafePath(BackupRootDir, filepath.Base(localFilePath))
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(safeLocal)
	if err != nil {
		return nil, fmt.Errorf("local backup file missing: %w", err)
	}
	filename := filepath.Base(safeLocal)
	if !prefixRe.MatchString(targetPrefix) {
		return nil, fmt.Errorf("invalid backup prefix: %q", targetPrefix)
	}

	client, remoteDir, err := dialRemoteSSH(cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	// Periodic SSH keepalive so multi-GB uploads do not drop through NAT/firewalls
	stopKA := make(chan struct{})
	defer close(stopKA)
	go func() {
		tk := time.NewTicker(30 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-stopKA:
				return
			case <-tk.C:
				_, _, _ = client.SendRequest("keepalive@openssh.com", true, nil)
			}
		}
	}()

	qDir := shellQuote(remoteDir)
	if _, err := runSSHCommand(client, fmt.Sprintf("mkdir -p %s && chmod 700 %s 2>/dev/null || true", qDir, qDir)); err != nil {
		return nil, fmt.Errorf("failed to prepare remote directory: %w", err)
	}

	remoteFinal := path.Join(remoteDir, filename)
	remoteTmp := remoteFinal + ".uploading"
	qFinal := shellQuote(remoteFinal)
	qTmp := shellQuote(remoteTmp)

	// 1. Stream local backup atomically to remote temp file, then rename on completion
	f, err := os.Open(safeLocal)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	sess.Stdin = f
	var stderr bytes.Buffer
	sess.Stderr = &stderr
	uploadCmd := fmt.Sprintf("cat > %s && chmod 600 %s && mv -f %s %s", qTmp, qTmp, qTmp, qFinal)
	uploadErr := sess.Run(uploadCmd)
	sess.Close()
	if uploadErr != nil {
		_, _ = runSSHCommand(client, fmt.Sprintf("rm -f %s", qTmp))
		return nil, fmt.Errorf("remote SSH upload failed: %v (%s)", uploadErr, strings.TrimSpace(stderr.String()))
	}

	// 2. Verify exact byte count on remote server before touching any previous backup
	sizeOut, err := runSSHCommand(client, fmt.Sprintf("stat -c '%%s' %s 2>/dev/null || wc -c < %s", qFinal, qFinal))
	if err != nil {
		return nil, fmt.Errorf("failed to verify uploaded remote file: %w", err)
	}
	remoteSize, _ := strconv.ParseInt(strings.TrimSpace(sizeOut), 10, 64)
	if remoteSize != fi.Size() {
		_, _ = runSSHCommand(client, fmt.Sprintf("rm -f %s", qFinal))
		return nil, fmt.Errorf("remote upload size mismatch (local=%d bytes, remote=%d bytes); previous remote backups preserved", fi.Size(), remoteSize)
	}

	// 3. After verified completion, clean up previous backup(s) for this target on remote server
	var pruned []string
	if cfg.PrunePrevious {
		keep := cfg.RemoteKeep
		if keep < 1 {
			keep = 1
		}
		// List all backups matching <targetPrefix>_*.tar.gz sorted newest-first
		listCmd := fmt.Sprintf("cd %s && ls -1t -- %s_*.tar.gz 2>/dev/null || true", qDir, shellQuote(targetPrefix))
		listOut, err := runSSHCommand(client, listCmd)
		if err == nil && strings.TrimSpace(listOut) != "" {
			var toDelete []string
			otherKept := 0
			maxOthers := keep - 1
			for _, line := range strings.Split(listOut, "\n") {
				name := strings.TrimSpace(line)
				if name == "" || name == filename || strings.Contains(name, "/") || strings.Contains(name, "..") {
					continue
				}
				if otherKept < maxOthers {
					otherKept++
					continue
				}
				toDelete = append(toDelete, name)
			}
			for _, oldName := range toDelete {
				delPath := path.Join(remoteDir, oldName)
				if _, err := runSSHCommand(client, fmt.Sprintf("rm -f %s", shellQuote(delPath))); err == nil {
					pruned = append(pruned, oldName)
				}
			}
		}
	}

	msg := fmt.Sprintf("Uploaded to %s:%s (%d bytes)", cfg.Host, remoteFinal, remoteSize)
	if len(pruned) > 0 {
		msg += fmt.Sprintf("; pruned %d previous remote backup(s): %s", len(pruned), strings.Join(pruned, ", "))
	}
	return &RemoteSSHUploadResult{
		RemotePath:  remoteFinal,
		SizeBytes:   remoteSize,
		PrunedFiles: pruned,
		Message:     msg,
	}, nil
}

var remoteArchiveNameRe = regexp.MustCompile(`^[a-zA-Z0-9._\-]+\.tar\.gz$`)

func (d *LinuxDriver) ListRemoteSSHBackups(cfg store.RemoteSSHBackupConfig) ([]RemoteSSHBackupFile, error) {
	client, remoteDir, err := dialRemoteSSH(cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	qDir := shellQuote(remoteDir)
	cmd := fmt.Sprintf(`if [ -d %s ]; then cd %s && for f in $(ls -1t -- *.tar.gz 2>/dev/null); do [ -f "$f" ] && stat -c '%%n|%%s|%%Y' -- "$f" 2>/dev/null; done; fi`, qDir, qDir)
	out, err := runSSHCommand(client, cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to list remote backups: %w", err)
	}

	files := make([]RemoteSSHBackupFile, 0)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 3 {
			continue
		}
		name := filepath.Base(strings.TrimSpace(parts[0]))
		if !remoteArchiveNameRe.MatchString(name) {
			continue
		}
		sz, _ := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		ts, _ := strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
		modStr := ""
		if ts > 0 {
			modStr = time.Unix(ts, 0).Format(time.RFC3339)
		}
		files = append(files, RemoteSSHBackupFile{
			Filename:   name,
			SizeBytes:  sz,
			ModifiedAt: modStr,
		})
	}
	return files, nil
}

func (d *LinuxDriver) DownloadRemoteSSHBackup(cfg store.RemoteSSHBackupConfig, filename string) (string, int64, error) {
	name := filepath.Base(strings.TrimSpace(filename))
	if !remoteArchiveNameRe.MatchString(name) || strings.Contains(name, "..") {
		return "", 0, fmt.Errorf("invalid remote backup filename: %q", filename)
	}
	if err := ensureBackupDir(); err != nil {
		return "", 0, err
	}
	localFinal, err := ResolveSafePath(BackupRootDir, name)
	if err != nil {
		return "", 0, err
	}
	localTmp := localFinal + ".downloading"

	client, remoteDir, err := dialRemoteSSH(cfg)
	if err != nil {
		return "", 0, err
	}
	defer client.Close()

	stopKA := make(chan struct{})
	defer close(stopKA)
	go func() {
		tk := time.NewTicker(30 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-stopKA:
				return
			case <-tk.C:
				_, _, _ = client.SendRequest("keepalive@openssh.com", true, nil)
			}
		}
	}()

	remotePath := path.Join(remoteDir, name)
	outFile, err := os.OpenFile(localTmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return "", 0, err
	}

	sess, err := client.NewSession()
	if err != nil {
		outFile.Close()
		_ = os.Remove(localTmp)
		return "", 0, err
	}
	sess.Stdout = outFile
	var stderr bytes.Buffer
	sess.Stderr = &stderr
	runErr := sess.Run(fmt.Sprintf("cat -- %s", shellQuote(remotePath)))
	sess.Close()
	outFile.Close()
	if runErr != nil {
		_ = os.Remove(localTmp)
		return "", 0, fmt.Errorf("remote SSH download failed: %v (%s)", runErr, strings.TrimSpace(stderr.String()))
	}

	fi, err := os.Stat(localTmp)
	if err != nil || fi.Size() == 0 {
		_ = os.Remove(localTmp)
		return "", 0, errors.New("downloaded remote backup file is empty or missing")
	}
	_ = os.Chmod(localTmp, 0600)
	if err := os.Rename(localTmp, localFinal); err != nil {
		_ = os.Remove(localTmp)
		return "", 0, err
	}
	return localFinal, fi.Size(), nil
}
