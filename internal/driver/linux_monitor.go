package driver

import (
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type rawNetSample struct {
	rx uint64
	tx uint64
}

func readProcNetDev() map[string]rawNetSample {
	out := make(map[string]rawNetSample)
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return out
	}
	lines := strings.Split(string(b), "\n")
	for _, line := range lines[2:] {
		idx := strings.Index(line, ":")
		if idx == -1 {
			continue
		}
		iface := strings.TrimSpace(line[:idx])
		if iface == "" || iface == "lo" || strings.HasPrefix(iface, "veth") || strings.HasPrefix(iface, "docker") {
			continue
		}
		fields := strings.Fields(line[idx+1:])
		if len(fields) < 10 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		out[iface] = rawNetSample{rx: rx, tx: tx}
	}
	return out
}

func readProcCPU() (idle, total uint64) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0
	}
	first := strings.SplitN(string(b), "\n", 2)[0]
	fields := strings.Fields(first)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	for i := 1; i < len(fields); i++ {
		v, _ := strconv.ParseUint(fields[i], 10, 64)
		total += v
		if i == 4 || i == 5 { // idle + iowait
			idle += v
		}
	}
	return idle, total
}

func readProcMem() (usedMB, totalMB uint64, pct float64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, 0
	}
	var totalKB, availKB uint64
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			totalKB = val
		case "MemAvailable:":
			availKB = val
		}
	}
	if totalKB == 0 {
		return 0, 0, 0
	}
	usedKB := totalKB - availKB
	usedMB = usedKB / 1024
	totalMB = totalKB / 1024
	pct = math.Round((float64(usedKB)/float64(totalKB))*1000) / 10
	return usedMB, totalMB, pct
}

func (d *LinuxDriver) startMonitorSampler() {
	d.monMu.Lock()
	if d.monStarted {
		d.monMu.Unlock()
		return
	}
	d.monStarted = true
	d.monMu.Unlock()

	go func() {
		prevNet := readProcNetDev()
		prevIdle, prevTotal := readProcCPU()
		prevAt := time.Now()

		// Populate initial point
		usedMB, totalMB, memPct := readProcMem()
		d.monMu.Lock()
		d.monMemUsedMB = usedMB
		d.monMemTotalMB = totalMB
		d.monMemPct = memPct
		for iface, s := range prevNet {
			d.monRxTotal += s.rx
			d.monTxTotal += s.tx
			d.monInterfaces = append(d.monInterfaces, NetInterfaceStat{
				Name: iface, RxTotal: s.rx, TxTotal: s.tx,
			})
		}
		d.monMu.Unlock()

		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		for now := range ticker.C {
			elapsed := now.Sub(prevAt).Seconds()
			if elapsed <= 0 {
				elapsed = 2
			}
			curNet := readProcNetDev()
			curIdle, curTotal := readProcCPU()
			usedMB, totalMB, memPct := readProcMem()

			var cpuPct float64
			if curTotal > prevTotal {
				dTotal := float64(curTotal - prevTotal)
				dIdle := float64(curIdle - prevIdle)
				cpuPct = math.Round(((dTotal-dIdle)/dTotal)*1000) / 10
				if cpuPct < 0 {
					cpuPct = 0
				}
				if cpuPct > 100 {
					cpuPct = 100
				}
			}

			var sumRxSec, sumTxSec float64
			var sumRxTot, sumTxTot uint64
			ifaces := make([]NetInterfaceStat, 0, len(curNet))
			for name, cur := range curNet {
				var rxSec, txSec float64
				if prev, ok := prevNet[name]; ok {
					if cur.rx >= prev.rx {
						rxSec = float64(cur.rx-prev.rx) / elapsed
					}
					if cur.tx >= prev.tx {
						txSec = float64(cur.tx-prev.tx) / elapsed
					}
				}
				sumRxSec += rxSec
				sumTxSec += txSec
				sumRxTot += cur.rx
				sumTxTot += cur.tx
				ifaces = append(ifaces, NetInterfaceStat{
					Name:       name,
					RxBytesSec: math.Round(rxSec*10) / 10,
					TxBytesSec: math.Round(txSec*10) / 10,
					RxTotal:    cur.rx,
					TxTotal:    cur.tx,
				})
			}
			sort.Slice(ifaces, func(i, j int) bool { return ifaces[i].Name < ifaces[j].Name })

			pt := TrafficPoint{
				Time:       now.Format("15:04:05"),
				RxBytesSec: math.Round(sumRxSec*10) / 10,
				TxBytesSec: math.Round(sumTxSec*10) / 10,
				CPUPercent: cpuPct,
				MemPercent: memPct,
			}

			d.monMu.Lock()
			d.monCPUPct = cpuPct
			d.monMemUsedMB = usedMB
			d.monMemTotalMB = totalMB
			d.monMemPct = memPct
			d.monRxSec = pt.RxBytesSec
			d.monTxSec = pt.TxBytesSec
			d.monRxTotal = sumRxTot
			d.monTxTotal = sumTxTot
			d.monInterfaces = ifaces
			d.monHistory = append(d.monHistory, pt)
			if len(d.monHistory) > 40 {
				d.monHistory = d.monHistory[len(d.monHistory)-40:]
			}
			d.monMu.Unlock()

			prevNet = curNet
			prevIdle, prevTotal = curIdle, curTotal
			prevAt = now
		}
	}()
}

func classifySoftware(comm, args string) (key, label, category string) {
	c := strings.ToLower(comm)
	a := strings.ToLower(args)
	switch {
	case strings.Contains(c, "openlitespeed") || strings.Contains(a, "/usr/local/ols/"):
		return "openlitespeed", "OpenLiteSpeed (Free)", "web"
	case strings.Contains(c, "litespeed") || strings.Contains(c, "lshttpd") || strings.Contains(c, "lscgid"):
		return "litespeed", "LiteSpeed Enterprise", "web"
	case strings.HasPrefix(c, "lsphp") || strings.Contains(a, "/lsphp"):
		return "lsphp", "LSPHP (LiteSpeed PHP)", "php"
	case strings.HasPrefix(c, "php-fpm") || strings.Contains(a, "php-fpm"):
		return "php-fpm", "PHP-FPM Havuzu", "php"
	case strings.HasPrefix(c, "php"):
		return "php-cli", "PHP CLI / Cron", "php"
	case strings.Contains(c, "mariadb") || strings.Contains(c, "mysqld"):
		return "mariadb", "MariaDB Server", "db"
	case c == "nginx":
		return "nginx", "Nginx Web Server", "web"
	case c == "velopanel":
		return "velopanel", "VeloPanel", "panel"
	case strings.Contains(c, "pure-ftpd"):
		return "pure-ftpd", "Pure-FTPd (FTP)", "web"
	case strings.Contains(c, "redis"):
		return "redis", "Redis Cache", "db"
	case c == "sshd":
		return "sshd", "OpenSSH Server", "system"
	case c == "cron":
		return "cron", "Cron Servisi", "system"
	case strings.HasPrefix(c, "systemd"):
		return "systemd", "Systemd (Sistem)", "system"
	default:
		return c, comm, "system"
	}
}

func (d *LinuxDriver) GetLiveMonitor() (*LiveMonitorReport, error) {
	d.monMu.RLock()
	rep := &LiveMonitorReport{
		Timestamp:    time.Now().Format("15:04:05"),
		CPUPercent:   d.monCPUPct,
		MemUsedMB:    d.monMemUsedMB,
		MemTotalMB:   d.monMemTotalMB,
		MemPercent:   d.monMemPct,
		RxBytesSec:   d.monRxSec,
		TxBytesSec:   d.monTxSec,
		RxTotalBytes: d.monRxTotal,
		TxTotalBytes: d.monTxTotal,
		Interfaces:   append([]NetInterfaceStat(nil), d.monInterfaces...),
		History:      append([]TrafficPoint(nil), d.monHistory...),
	}
	d.monMu.RUnlock()

	// Collect per-process CPU & RSS memory via ps
	out, err := runCmd(4*time.Second, "ps", "-eo", "pid=,user=,pcpu=,pmem=,rss=,comm=,args=", "--no-headers")
	if err != nil {
		return rep, nil
	}

	swMap := make(map[string]*SoftwareUsage)
	var procs []ProcessUsage

	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 7 {
			continue
		}
		pid, _ := strconv.Atoi(fields[0])
		user := fields[1]
		cpuPct, _ := strconv.ParseFloat(fields[2], 64)
		memPct, _ := strconv.ParseFloat(fields[3], 64)
		rssKB, _ := strconv.ParseFloat(fields[4], 64)
		comm := fields[5]
		args := strings.Join(fields[6:], " ")
		if comm == "ps" {
			continue
		}
		memMB := math.Round((rssKB/1024.0)*100) / 100

		key, label, cat := classifySoftware(comm, args)
		sw, ok := swMap[key]
		if !ok {
			sw = &SoftwareUsage{
				Name:     label,
				Key:      key,
				Category: cat,
				User:     user,
			}
			swMap[key] = sw
		}
		sw.Instances++
		sw.CPUPercent = math.Round((sw.CPUPercent+cpuPct)*10) / 10
		sw.MemMB = math.Round((sw.MemMB+memMB)*100) / 100
		sw.MemPercent = math.Round((sw.MemPercent+memPct)*100) / 100

		if len(args) > 90 {
			args = args[:90] + "..."
		}
		if memMB >= 1.0 || cpuPct > 0 {
			procs = append(procs, ProcessUsage{
				PID:        pid,
				User:       user,
				Name:       label,
				Command:    args,
				CPUPercent: cpuPct,
				MemMB:      memMB,
				MemPercent: memPct,
			})
		}
	}

	swList := make([]SoftwareUsage, 0, len(swMap))
	for _, sw := range swMap {
		if sw.MemMB >= 0.5 || sw.CPUPercent > 0 || sw.Category != "system" {
			swList = append(swList, *sw)
		}
	}
	sort.Slice(swList, func(i, j int) bool {
		if swList[i].MemMB != swList[j].MemMB {
			return swList[i].MemMB > swList[j].MemMB
		}
		return swList[i].CPUPercent > swList[j].CPUPercent
	})
	if len(swList) > 16 {
		swList = swList[:16]
	}

	sort.Slice(procs, func(i, j int) bool {
		if procs[i].CPUPercent != procs[j].CPUPercent {
			return procs[i].CPUPercent > procs[j].CPUPercent
		}
		return procs[i].MemMB > procs[j].MemMB
	})
	if len(procs) > 20 {
		procs = procs[:20]
	}

	rep.Software = swList
	rep.TopProcesses = procs
	return rep, nil
}
