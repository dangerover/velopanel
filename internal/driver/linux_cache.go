package driver

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (d *LinuxDriver) isRedisInstalled() bool {
	_, err := exec.LookPath("redis-server")
	return err == nil
}

func (d *LinuxDriver) isMemcachedInstalled() bool {
	_, err := exec.LookPath("memcached")
	return err == nil
}

func readRedisConfValue(key string) string {
	b, err := os.ReadFile("/etc/redis/redis.conf")
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(key) + `\s+(.+?)\s*$`)
	if m := re.FindStringSubmatch(string(b)); len(m) > 1 {
		val := strings.TrimSpace(m[1])
		return strings.Trim(val, `"'`)
	}
	return ""
}

func parseRedisSizeMB(s string) int {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	mult := 1.0 / (1024.0 * 1024.0)
	numStr := s
	switch {
	case strings.HasSuffix(s, "gb"):
		mult = 1024.0
		numStr = strings.TrimSuffix(s, "gb")
	case strings.HasSuffix(s, "g"):
		mult = 1024.0
		numStr = strings.TrimSuffix(s, "g")
	case strings.HasSuffix(s, "mb"):
		mult = 1.0
		numStr = strings.TrimSuffix(s, "mb")
	case strings.HasSuffix(s, "m"):
		mult = 1.0
		numStr = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "kb"):
		mult = 1.0 / 1024.0
		numStr = strings.TrimSuffix(s, "kb")
	case strings.HasSuffix(s, "k"):
		mult = 1.0 / 1024.0
		numStr = strings.TrimSuffix(s, "k")
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
	if err != nil {
		return 0
	}
	return int(v * mult)
}

func runRedisCLI(args ...string) (string, error) {
	cmd := exec.Command("redis-cli", args...)
	env := os.Environ()
	if pass := readRedisConfValue("requirepass"); pass != "" {
		env = append(env, "REDISCLI_AUTH="+pass)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func detectPHPExtVersions(extName string) []string {
	var found []string
	for _, v := range supportedPHPVersions {
		if _, err := os.Stat(fmt.Sprintf("/usr/bin/php%s", v)); err != nil {
			continue
		}
		if out, err := runCmd(3*time.Second, fmt.Sprintf("php%s", v), "-m"); err == nil {
			for _, line := range strings.Split(out, "\n") {
				if strings.EqualFold(strings.TrimSpace(line), extName) {
					found = append(found, "PHP "+v)
					break
				}
			}
		}
	}
	return found
}

func (d *LinuxDriver) GetCacheStatus() (*CacheStatus, error) {
	d.mu.RLock()
	instRun := d.cacheInstallRunning
	instSvc := d.cacheInstallService
	instLog := d.cacheInstallLog.String()
	d.mu.RUnlock()

	st := &CacheStatus{
		Redis: RedisStatus{
			Host: "127.0.0.1",
			Port: 6379,
		},
		Memcached: MemcachedStatus{
			Host:        "127.0.0.1",
			Port:        11211,
			MaxMemoryMB: 64,
		},
		InstallRunning: instRun,
		InstallService: instSvc,
		InstallLog:     instLog,
	}

	// --- Redis ---
	st.Redis.Installed = d.isRedisInstalled()
	st.Redis.PHPExtensions = detectPHPExtVersions("redis")
	if st.Redis.Installed {
		if out, err := runCmd(3*time.Second, "redis-server", "--version"); err == nil {
			re := regexp.MustCompile(`v=([0-9]+\.[0-9]+\.[0-9]+)`)
			if m := re.FindStringSubmatch(out); len(m) > 1 {
				st.Redis.Version = m[1]
			}
		}
		if pStr := readRedisConfValue("port"); pStr != "" {
			if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
				st.Redis.Port = p
			}
		}
		st.Redis.MaxMemoryMB = parseRedisSizeMB(readRedisConfValue("maxmemory"))
		st.Redis.PasswordSet = readRedisConfValue("requirepass") != ""
		if act, err := runCmd(3*time.Second, "systemctl", "is-active", "redis-server"); err == nil && strings.TrimSpace(act) == "active" {
			st.Redis.Active = true
			if info, err := runRedisCLI("-p", strconv.Itoa(st.Redis.Port), "INFO"); err == nil {
				var hits, misses int64
				keyRe := regexp.MustCompile(`keys=(\d+)`)
				for _, line := range strings.Split(info, "\n") {
					line = strings.TrimSpace(line)
					if !strings.Contains(line, ":") || strings.HasPrefix(line, "#") {
						continue
					}
					parts := strings.SplitN(line, ":", 2)
					k, v := parts[0], strings.TrimSpace(parts[1])
					switch k {
					case "used_memory":
						if b, err := strconv.ParseFloat(v, 64); err == nil {
							st.Redis.UsedMemoryMB = float64(int((b/(1024*1024))*100)) / 100
						}
					case "maxmemory":
						if b, err := strconv.ParseInt(v, 10, 64); err == nil && b > 0 {
							st.Redis.MaxMemoryMB = int(b / (1024 * 1024))
						}
					case "connected_clients":
						st.Redis.ConnectedClients, _ = strconv.Atoi(v)
					case "uptime_in_seconds":
						st.Redis.UptimeSeconds, _ = strconv.ParseInt(v, 10, 64)
					case "keyspace_hits":
						hits, _ = strconv.ParseInt(v, 10, 64)
					case "keyspace_misses":
						misses, _ = strconv.ParseInt(v, 10, 64)
					default:
						if strings.HasPrefix(k, "db") {
							if m := keyRe.FindStringSubmatch(v); len(m) > 1 {
								cnt, _ := strconv.ParseInt(m[1], 10, 64)
								st.Redis.TotalKeys += cnt
							}
						}
					}
				}
				if hits+misses > 0 {
					st.Redis.HitRatePercent = float64(int((float64(hits)/float64(hits+misses))*1000)) / 10
				}
			}
		}
	}

	// --- Memcached ---
	st.Memcached.Installed = d.isMemcachedInstalled()
	st.Memcached.PHPExtensions = detectPHPExtVersions("memcached")
	if st.Memcached.Installed {
		if out, err := runCmd(3*time.Second, "memcached", "-h"); err == nil {
			first := strings.TrimSpace(strings.Split(out, "\n")[0])
			re := regexp.MustCompile(`([0-9]+\.[0-9]+\.[0-9]+)`)
			if m := re.FindStringSubmatch(first); len(m) > 1 {
				st.Memcached.Version = m[1]
			}
		}
		if b, err := os.ReadFile("/etc/memcached.conf"); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "-m ") {
					if v, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "-m "))); err == nil && v > 0 {
						st.Memcached.MaxMemoryMB = v
					}
				} else if strings.HasPrefix(line, "-p ") {
					if v, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "-p "))); err == nil && v > 0 {
						st.Memcached.Port = v
					}
				} else if strings.HasPrefix(line, "-l ") {
					st.Memcached.Host = strings.TrimSpace(strings.TrimPrefix(line, "-l "))
				}
			}
		}
		if act, err := runCmd(3*time.Second, "systemctl", "is-active", "memcached"); err == nil && strings.TrimSpace(act) == "active" {
			st.Memcached.Active = true
			if stats, err := queryMemcachedStats(st.Memcached.Host, st.Memcached.Port); err == nil {
				if v, ok := stats["bytes"]; ok {
					if b, err := strconv.ParseFloat(v, 64); err == nil {
						st.Memcached.UsedMemoryMB = float64(int((b/(1024*1024))*100)) / 100
					}
				}
				if v, ok := stats["limit_maxbytes"]; ok {
					if b, err := strconv.ParseInt(v, 10, 64); err == nil && b > 0 {
						st.Memcached.MaxMemoryMB = int(b / (1024 * 1024))
					}
				}
				if v, ok := stats["curr_items"]; ok {
					st.Memcached.CurrItems, _ = strconv.ParseInt(v, 10, 64)
				}
				if v, ok := stats["curr_connections"]; ok {
					st.Memcached.Connections, _ = strconv.Atoi(v)
				}
				if v, ok := stats["uptime"]; ok {
					st.Memcached.UptimeSeconds, _ = strconv.ParseInt(v, 10, 64)
				}
				hits, _ := strconv.ParseInt(stats["get_hits"], 10, 64)
				misses, _ := strconv.ParseInt(stats["get_misses"], 10, 64)
				if hits+misses > 0 {
					st.Memcached.HitRatePercent = float64(int((float64(hits)/float64(hits+misses))*1000)) / 10
				}
			}
		}
	}

	return st, nil
}

func queryMemcachedStats(host string, port int) (map[string]string, error) {
	if host == "" {
		host = "127.0.0.1"
	}
	if port <= 0 {
		port = 11211
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("stats\r\n")); err != nil {
		return nil, err
	}
	res := make(map[string]string)
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "END" {
			break
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[0] == "STAT" {
			res[fields[1]] = fields[2]
		}
	}
	return res, nil
}

func flushMemcached(host string, port int) error {
	if host == "" {
		host = "127.0.0.1"
	}
	if port <= 0 {
		port = 11211
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("flush_all\r\n")); err != nil {
		return err
	}
	buf := make([]byte, 64)
	n, _ := conn.Read(buf)
	if !strings.Contains(string(buf[:n]), "OK") {
		return fmt.Errorf("memcached flush yaniti: %s", strings.TrimSpace(string(buf[:n])))
	}
	return nil
}

func (d *LinuxDriver) appendCacheLog(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cacheInstallLog.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		d.cacheInstallLog.WriteByte('\n')
	}
}

func (d *LinuxDriver) InstallCacheService(service string) error {
	service = strings.ToLower(strings.TrimSpace(service))
	if service != "redis" && service != "memcached" {
		return fmt.Errorf("gecersiz cache servisi: %s", service)
	}
	d.mu.Lock()
	if d.cacheInstallRunning {
		cur := d.cacheInstallService
		d.mu.Unlock()
		return fmt.Errorf("%s kurulumu zaten devam ediyor", cur)
	}
	d.cacheInstallRunning = true
	d.cacheInstallService = service
	d.cacheInstallLog.Reset()
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.cacheInstallRunning = false
			d.mu.Unlock()
		}()

		if service == "redis" {
			d.appendCacheLog("=== [Redis] redis-server ve PHP/LSPHP eklentileri kuruluyor ===")
			script := `set -u
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y redis-server

# Secure local-only bind & sane memory defaults
if [ -f /etc/redis/redis.conf ]; then
  sed -i 's/^supervised .*/supervised systemd/' /etc/redis/redis.conf
  if ! grep -q '^maxmemory ' /etc/redis/redis.conf; then
    echo "maxmemory 256mb" >> /etc/redis/redis.conf
  fi
  if ! grep -q '^maxmemory-policy ' /etc/redis/redis.conf; then
    echo "maxmemory-policy allkeys-lru" >> /etc/redis/redis.conf
  fi
fi

systemctl enable --now redis-server
systemctl restart redis-server

echo "=== PHP & LSPHP Redis eklentileri kuruluyor ==="
for v in 7.4 8.1 8.2 8.3 8.4 8.5 8.6; do
  if [ -x "/usr/bin/php${v}" ]; then
    if apt-cache show "php${v}-redis" >/dev/null 2>&1; then
      apt-get install -y "php${v}-redis" || true
      systemctl is-active --quiet "php${v}-fpm" && systemctl restart "php${v}-fpm" || true
    fi
  fi
done
for short in 74 81 82 83 84 85 86; do
  if [ -d "/usr/local/lsws/lsphp${short}" ]; then
    apt-cache show "lsphp${short}-redis" >/dev/null 2>&1 && apt-get install -y "lsphp${short}-redis" || true
  fi
done
[ -x /usr/local/lsws/bin/lswsctrl ] && /usr/local/lsws/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/lsws/bin/lswsctrl reload || true
[ -x /usr/local/ols/bin/lswsctrl ] && /usr/local/ols/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/ols/bin/lswsctrl reload || true

redis-server --version
redis-cli ping || true
echo "=== Redis basariyla kuruldu ve aktif edildi! ==="`
			out, err := runBashWithLog(8*time.Minute, script)
			d.appendCacheLog(tailString(out, 3000))
			if err != nil {
				d.appendCacheLog("HATA (Redis): " + err.Error())
			}
			return
		}

		// Memcached
		d.appendCacheLog("=== [Memcached] memcached ve PHP/LSPHP eklentileri kuruluyor ===")
		script := `set -u
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y memcached libmemcached-tools

if [ -f /etc/memcached.conf ]; then
  sed -i 's/^-m .*/-m 256/' /etc/memcached.conf
  sed -i 's/^-l .*/-l 127.0.0.1/' /etc/memcached.conf
fi

systemctl enable --now memcached
systemctl restart memcached

echo "=== PHP & LSPHP Memcached eklentileri kuruluyor ==="
for v in 7.4 8.1 8.2 8.3 8.4 8.5 8.6; do
  if [ -x "/usr/bin/php${v}" ]; then
    if apt-cache show "php${v}-memcached" >/dev/null 2>&1; then
      apt-get install -y "php${v}-memcached" || true
      systemctl is-active --quiet "php${v}-fpm" && systemctl restart "php${v}-fpm" || true
    fi
  fi
done
for short in 74 81 82 83 84 85 86; do
  if [ -d "/usr/local/lsws/lsphp${short}" ]; then
    apt-cache show "lsphp${short}-memcached" >/dev/null 2>&1 && apt-get install -y "lsphp${short}-memcached" || true
  fi
done
[ -x /usr/local/lsws/bin/lswsctrl ] && /usr/local/lsws/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/lsws/bin/lswsctrl reload || true
[ -x /usr/local/ols/bin/lswsctrl ] && /usr/local/ols/bin/lswsctrl status >/dev/null 2>&1 && /usr/local/ols/bin/lswsctrl reload || true

memcached -h | head -n 1
systemctl is-active memcached
echo "=== Memcached basariyla kuruldu ve aktif edildi! ==="`
		out, err := runBashWithLog(8*time.Minute, script)
		d.appendCacheLog(tailString(out, 3000))
		if err != nil {
			d.appendCacheLog("HATA (Memcached): " + err.Error())
		}
	}()

	return nil
}

func (d *LinuxDriver) ControlCacheService(service, action string) error {
	service = strings.ToLower(strings.TrimSpace(service))
	action = strings.ToLower(strings.TrimSpace(action))
	if service == "redis" {
		if !d.isRedisInstalled() {
			return errors.New("Redis henuz kurulu degil")
		}
		if action == "flush" {
			out, err := runRedisCLI("FLUSHALL")
			if err != nil {
				return fmt.Errorf("Redis flush hatasi: %s", strings.TrimSpace(out))
			}
			return nil
		}
		switch action {
		case "start", "stop", "restart":
			_, err := runCmd(20*time.Second, "systemctl", action, "redis-server")
			return err
		default:
			return fmt.Errorf("gecersiz islem: %s", action)
		}
	}
	if service == "memcached" {
		if !d.isMemcachedInstalled() {
			return errors.New("Memcached henuz kurulu degil")
		}
		if action == "flush" {
			return flushMemcached("127.0.0.1", 11211)
		}
		switch action {
		case "start", "stop", "restart":
			_, err := runCmd(20*time.Second, "systemctl", action, "memcached")
			return err
		default:
			return fmt.Errorf("gecersiz islem: %s", action)
		}
	}
	return fmt.Errorf("gecersiz cache servisi: %s", service)
}

func (d *LinuxDriver) UpdateCacheConfig(service string, maxMemoryMB int, password string) error {
	service = strings.ToLower(strings.TrimSpace(service))
	if maxMemoryMB < 32 || maxMemoryMB > 65536 {
		return errors.New("bellek limiti 32 MB ile 65536 MB arasinda olmalidir")
	}
	if strings.ContainsAny(password, "\r\n\x00\"'") {
		return errors.New("sifre gecersiz karakter iceriyor")
	}

	if service == "redis" {
		if !d.isRedisInstalled() {
			return errors.New("Redis henuz kurulu degil")
		}
		b, err := os.ReadFile("/etc/redis/redis.conf")
		if err != nil {
			return err
		}
		content := string(b)
		reMem := regexp.MustCompile(`(?m)^#?\s*maxmemory\s+.*$`)
		if reMem.MatchString(content) {
			content = reMem.ReplaceAllString(content, fmt.Sprintf("maxmemory %dmb", maxMemoryMB))
		} else {
			content += fmt.Sprintf("\nmaxmemory %dmb\n", maxMemoryMB)
		}
		// Only change requirepass if caller provided a non-empty password or "__CLEAR__"
		if password == "__CLEAR__" {
			rePass := regexp.MustCompile(`(?m)^\s*requirepass\s+.*$`)
			content = rePass.ReplaceAllString(content, "# requirepass cleared")
		} else if password != "" {
			rePass := regexp.MustCompile(`(?m)^#?\s*requirepass\s+.*$`)
			if rePass.MatchString(content) {
				content = rePass.ReplaceAllString(content, fmt.Sprintf("requirepass %s", password))
			} else {
				content += fmt.Sprintf("\nrequirepass %s\n", password)
			}
		}
		if err := os.WriteFile("/etc/redis/redis.conf", []byte(content), 0640); err != nil {
			return err
		}
		_, err = runCmd(20*time.Second, "systemctl", "restart", "redis-server")
		return err
	}

	if service == "memcached" {
		if !d.isMemcachedInstalled() {
			return errors.New("Memcached henuz kurulu degil")
		}
		b, err := os.ReadFile("/etc/memcached.conf")
		if err != nil {
			return err
		}
		content := string(b)
		reMem := regexp.MustCompile(`(?m)^-m\s+\d+.*$`)
		if reMem.MatchString(content) {
			content = reMem.ReplaceAllString(content, fmt.Sprintf("-m %d", maxMemoryMB))
		} else {
			content += fmt.Sprintf("\n-m %d\n", maxMemoryMB)
		}
		if err := os.WriteFile("/etc/memcached.conf", []byte(content), 0644); err != nil {
			return err
		}
		_, err = runCmd(20*time.Second, "systemctl", "restart", "memcached")
		return err
	}

	return fmt.Errorf("gecersiz cache servisi: %s", service)
}
