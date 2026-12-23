package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"

	"velopanel/internal/driver"
)

var termUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return strings.EqualFold(u.Host, r.Host)
	},
}

type termControlMsg struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	su := getSession(r)
	if su == nil {
		writeError(w, http.StatusUnauthorized, "Oturum gerekli")
		return
	}

	siteID := strings.TrimSpace(r.URL.Query().Get("site_id"))
	workDir := "/root"
	runAsUser := ""
	targetLabel := "root"

	if su.IsAdmin() {
		if siteID != "" {
			if st, ok := s.store.GetSite(siteID); ok {
				if info, err := os.Stat(st.RootDir); err == nil && info.IsDir() {
					workDir = st.RootDir
					targetLabel = "root@" + st.Domain
				}
			}
		}
	} else {
		// Site user terminal is strictly limited to isolated sites with their own dedicated OS user
		if siteID == "" {
			siteID = su.SiteID
		}
		if !su.CanSite(siteID, "files") {
			writeError(w, http.StatusForbidden, "Terminal erisimi icin dosya yetkisi gereklidir")
			return
		}
		st, ok := s.store.GetSite(siteID)
		if !ok {
			writeError(w, http.StatusNotFound, "Site bulunamadi")
			return
		}
		if !st.Isolated && s.driver.Mode() == "linux" {
			writeError(w, http.StatusForbidden, "Site kullanicisi terminali yalnizca izole Linux kullanicili sitelerde aktif edilebilir")
			return
		}
		workDir = st.RootDir
		runAsUser = driver.RuntimeUser(&st)
		targetLabel = su.Username + "@" + st.Domain
	}

	conn, err := termUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	s.store.LogActivity("terminal_open", targetLabel, "ok", "Web Terminal oturumu baslatildi ("+clientIP(r)+")")

	// Mock mode: clean interactive demo echo shell
	if s.driver.Mode() != "linux" {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("\r\n\x1b[32mVeloPanel Web Terminal (Demo / Mock Mode)\x1b[0m\r\n"+targetLabel+":~$ "))
		var lineBuf strings.Builder
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if mt == websocket.TextMessage && strings.HasPrefix(string(msg), `{"type":"resize"`) {
				continue
			}
			for _, ch := range string(msg) {
				switch ch {
				case '\r', '\n':
					cmdTxt := strings.TrimSpace(lineBuf.String())
					lineBuf.Reset()
					_ = conn.WriteMessage(websocket.TextMessage, []byte("\r\n"))
					if cmdTxt == "exit" {
						return
					}
					if cmdTxt != "" {
						_ = conn.WriteMessage(websocket.TextMessage, []byte("[mock] executed: "+cmdTxt+"\r\n"))
					}
					_ = conn.WriteMessage(websocket.TextMessage, []byte(targetLabel+":~$ "))
				case 127, 8:
					if lineBuf.Len() > 0 {
						s := lineBuf.String()
						lineBuf.Reset()
						lineBuf.WriteString(s[:len(s)-1])
						_ = conn.WriteMessage(websocket.TextMessage, []byte("\b \b"))
					}
				default:
					lineBuf.WriteRune(ch)
					_ = conn.WriteMessage(websocket.TextMessage, []byte(string(ch)))
				}
			}
		}
	}

	// Linux Production Mode: real interactive PTY shell
	var cmd *exec.Cmd
	if runAsUser != "" {
		cmd = exec.Command("runuser", "-u", runAsUser, "--", "/bin/bash", "-i")
	} else {
		shell := "/bin/bash"
		if _, err := os.Stat(shell); err != nil {
			shell = "/bin/sh"
		}
		cmd = exec.Command(shell, "-l")
	}
	if info, err := os.Stat(workDir); err == nil && info.IsDir() {
		cmd.Dir = workDir
	}
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 30, Cols: 110})
	if err != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("\r\n\x1b[31mPTY baslatilamadi: "+err.Error()+"\x1b[0m\r\n"))
		return
	}

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			_ = ptmx.Close()
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			_ = cmd.Wait()
		})
	}
	defer cleanup()

	var writeMu sync.Mutex
	done := make(chan struct{})

	// PTY stdout -> WebSocket
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				writeMu.Lock()
				werr := conn.WriteMessage(websocket.BinaryMessage, buf[:n])
				writeMu.Unlock()
				if werr != nil {
					return
				}
			}
			if err != nil {
				if err != io.EOF {
					writeMu.Lock()
					_ = conn.WriteMessage(websocket.TextMessage, []byte("\r\n[Oturum sonlandi]\r\n"))
					writeMu.Unlock()
				}
				return
			}
		}
	}()

	// WebSocket -> PTY stdin / resize
	go func() {
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				cleanup()
				return
			}
			if mt == websocket.TextMessage && len(msg) > 2 && msg[0] == '{' {
				var ctrl termControlMsg
				if json.Unmarshal(msg, &ctrl) == nil && ctrl.Type == "resize" && ctrl.Cols > 0 && ctrl.Rows > 0 {
					_ = pty.Setsize(ptmx, &pty.Winsize{Cols: ctrl.Cols, Rows: ctrl.Rows})
					continue
				}
			}
			if _, err := ptmx.Write(msg); err != nil {
				cleanup()
				return
			}
		}
	}()

	<-done
}
