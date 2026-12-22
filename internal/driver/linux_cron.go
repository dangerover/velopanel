package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"velopanel/internal/store"
)

const (
	cronFilePath = "/etc/cron.d/velopanel"
	cronLogDir   = "/var/log/velopanel-cron"
)

func (d *LinuxDriver) SyncCronJobs(jobs []store.CronJob) error {
	if err := os.MkdirAll(cronLogDir, 0775); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "root:www-data", cronLogDir)

	var b strings.Builder
	b.WriteString("# Managed by VeloPanel — DO NOT EDIT MANUALLY\n")
	b.WriteString("SHELL=/bin/bash\n")
	b.WriteString("PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n\n")

	for _, job := range jobs {
		if !job.Enabled {
			continue
		}
		if err := ValidateCronSchedule(job.Schedule); err != nil {
			continue
		}
		if err := ValidateCronUser(job.User); err != nil {
			continue
		}
		if err := ValidateCronCommand(job.Command); err != nil {
			continue
		}
		label := strings.NewReplacer("\n", " ", "\r", " ").Replace(job.Name)
		if job.SiteDomain != "" {
			label += " (" + job.SiteDomain + ")"
		} else {
			label += " (Sistem/Root)"
		}
		logFile := filepath.Join(cronLogDir, shellSafe(job.ID)+".log")
		if job.Isolated && job.User != "root" {
			f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			f.Close()
			if err = tenantCommand("chown", cronIdentity(job), logFile); err != nil {
				return err
			}
		}
		// Escape % in cron commands per crontab(5) specification
		safeCmd := strings.ReplaceAll(strings.TrimSpace(job.Command), "%", `\%`)
		b.WriteString(fmt.Sprintf("# [%s] %s\n", job.ID, label))
		b.WriteString(fmt.Sprintf("%s %s ( %s ) >> %s 2>&1\n\n", strings.TrimSpace(job.Schedule), cronIdentity(job), safeCmd, logFile))
	}

	tmp := cronFilePath + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, cronFilePath); err != nil {
		return err
	}
	_, _ = runCmd(5*time.Second, "chown", "root:root", cronFilePath)
	_, _ = runCmd(5*time.Second, "chmod", "644", cronFilePath)
	return nil
}

func (d *LinuxDriver) RunCronJobNow(job store.CronJob) (string, error) {
	if err := ValidateCronUser(job.User); err != nil {
		return "", err
	}
	if err := ValidateCronCommand(job.Command); err != nil {
		return "", err
	}
	_ = os.MkdirAll(cronLogDir, 0775)
	_, _ = runCmd(5*time.Second, "chown", "root:www-data", cronLogDir)

	var out string
	var err error
	if job.User == "www-data" {
		out, err = runCmd(60*time.Second, "su", "-s", "/bin/bash", cronIdentity(job), "-c", job.Command)
	} else {
		out, err = runCmd(60*time.Second, "bash", "-c", job.Command)
	}

	logFile := filepath.Join(cronLogDir, shellSafe(job.ID)+".log")
	stamp := fmt.Sprintf("[%s] Manual Run (%s)\n%s\n", time.Now().Format("2006-01-02 15:04:05"), job.User, out)
	if f, ferr := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0664); ferr == nil {
		_, _ = f.WriteString(stamp)
		f.Close()
	}

	if err != nil {
		return out, err
	}
	if strings.TrimSpace(out) == "" {
		out = "(Komut basariyla tamamlandi — cikti yok)"
	}
	return out, nil
}

func (d *LinuxDriver) GetCronJobLog(jobID string, lines int) (string, error) {
	if lines <= 0 || lines > 500 {
		lines = 100
	}
	logFile := filepath.Join(cronLogDir, shellSafe(jobID)+".log")
	if _, err := os.Stat(logFile); os.IsNotExist(err) {
		return "(Bu cron isi icin henuz log kaydi yok)", nil
	}
	out, err := runCmd(5*time.Second, "tail", "-n", strconv.Itoa(lines), logFile)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "" {
		return "(Log dosyasi bos)", nil
	}
	return out, nil
}
