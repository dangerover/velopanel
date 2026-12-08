package driver

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func (d *LinuxDriver) isPureFTPdInstalled() bool {
	_, err := exec.LookPath("pure-pw")
	return err == nil
}

func (d *LinuxDriver) GetFTPStatus() (*FTPStatus, error) {
	installed := d.isPureFTPdInstalled()
	active := false
	if installed {
		if st, err := runCmd(3*time.Second, "systemctl", "is-active", "pure-ftpd"); err == nil && strings.TrimSpace(st) == "active" {
			active = true
		}
	}
	return &FTPStatus{
		Installed:    installed,
		Active:       active,
		Host:         d.GetServerPublicIP(),
		Port:         21,
		PassiveRange: "30000-30500",
		TLSEnabled:   true,
	}, nil
}

func runPurePWWithPass(pass string, args ...string) error {
	cmd := exec.Command("pure-pw", args...)
	cmd.Stdin = strings.NewReader(pass + "\n" + pass + "\n")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pure-pw hatasi: %s %s", err.Error(), strings.TrimSpace(out.String()))
	}
	return nil
}

func (d *LinuxDriver) CreateFTPAccount(username, password, directory string) error {
	if !d.isPureFTPdInstalled() {
		return errors.New("Pure-FTPd sunucusu kurulu degil")
	}
	if err := ValidateFTPUsername(username); err != nil {
		return err
	}
	if len(password) < 6 {
		return errors.New("FTP sifresi en az 6 karakter olmalidir")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		return err
	}
	_, _ = runCmd(10*time.Second, "chown", "-R", "www-data:www-data", directory)

	if err := runPurePWWithPass(password, "useradd", username, "-u", "www-data", "-g", "www-data", "-d", directory, "-m"); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "pure-pw", "mkdb")
	return nil
}

func (d *LinuxDriver) ChangeFTPPassword(username, password string) error {
	if !d.isPureFTPdInstalled() {
		return errors.New("Pure-FTPd sunucusu kurulu degil")
	}
	if err := ValidateFTPUsername(username); err != nil {
		return err
	}
	if len(password) < 6 {
		return errors.New("FTP sifresi en az 6 karakter olmalidir")
	}
	if err := runPurePWWithPass(password, "passwd", username, "-m"); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "pure-pw", "mkdb")
	return nil
}

func (d *LinuxDriver) DeleteFTPAccount(username string) error {
	if !d.isPureFTPdInstalled() {
		return nil
	}
	if err := ValidateFTPUsername(username); err != nil {
		return err
	}
	_, _ = runCmd(10*time.Second, "pure-pw", "userdel", username, "-m")
	_, _ = runCmd(5*time.Second, "pure-pw", "mkdb")
	return nil
}
