package server

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/brasil1812/CtrlQR/internal/input"
	"github.com/brasil1812/CtrlQR/internal/security"
	"github.com/gorilla/websocket"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	sessionCookieName  = "ctrlqr_session"
	maxWSMessageBytes  = 1024 // 1 KB max payload per WebSocket message
	maxTextChars       = 200
	maxURLChars        = 800
	maxTCPConnsPerPort = 24 // prevents idle keep-alive TCP socket exhaustion
)

type WiFiInfo struct {
	Enabled    bool   `json:"enabled"`
	SSID       string `json:"ssid,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	QRPayload  string `json:"qrPayload,omitempty"`
}

type Command struct {
	Type   string `json:"t"`
	DX     int32  `json:"dx,omitempty"`
	DY     int32  `json:"dy,omitempty"`
	Button string `json:"b,omitempty"`
	Action string `json:"a,omitempty"`
	Value  string `json:"v,omitempty"`
}

type Ack struct {
	Type   string `json:"t"`
	Action string `json:"a,omitempty"`
}

type Server struct {
	guard      *security.Guard
	webFS      fs.FS
	localIP    string
	port       int
	wifi       WiFiInfo
	onShutdown func()
	upgrader   websocket.Upgrader

	wsMu     sync.Mutex
	activeWS *websocket.Conn
}

func New(guard *security.Guard, webFS fs.FS, localIP string, port int, wifi WiFiInfo, onShutdown func()) *Server {
	s := &Server{
		guard:      guard,
		webFS:      webFS,
		localIP:    localIP,
		port:       port,
		wifi:       wifi,
		onShutdown: onShutdown,
	}
	s.upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     s.checkOrigin,
	}
	return s
}

func (s *Server) PairURL() string {
	return fmt.Sprintf("http://%s:%d/?token=%s", s.localIP, s.port, s.guard.Token())
}

func (s *Server) SetupURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/setup", s.port)
}

func (s *Server) ResetSession() error {
	if _, err := s.guard.ResetSession(); err != nil {
		return err
	}
	s.wsMu.Lock()
	if s.activeWS != nil {
		_ = s.activeWS.Close()
		s.activeWS = nil
	}
	s.wsMu.Unlock()
	input.ReleaseAll()
	log.Printf("[CtrlQR] Sessao resetada e token rotacionado.")
	return nil
}

func (s *Server) triggerShutdown() {
	if s.onShutdown != nil {
		go func() {
			time.Sleep(120 * time.Millisecond)
			s.onShutdown()
		}()
	}
}

// CheckOrigin validates WebSocket Origin against the request Host (scheme http/https only).
func CheckOrigin(origin, host string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

func (s *Server) checkOrigin(r *http.Request) bool {
	return CheckOrigin(r.Header.Get("Origin"), r.Host)
}

func (s *Server) HTTPServer() *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/setup", s.onlyLoopback(s.handleSetup))
	mux.HandleFunc("/api/status", s.onlyLoopback(s.handleStatus))
	mux.HandleFunc("/api/qr.png", s.onlyLoopback(s.handleQRPNG))
	mux.HandleFunc("/api/wifi-qr.png", s.onlyLoopback(s.handleWiFiQRPNG))
	mux.HandleFunc("/api/reset", s.onlyLoopback(s.handleReset))
	mux.HandleFunc("/api/shutdown", s.onlyLoopback(s.handleShutdown))

	mux.HandleFunc("/ws", s.withGuard(s.handleWS))
	mux.HandleFunc("/logo.png", s.withGuard(s.handlePublicAsset("logo.png", "image/png")))
	mux.HandleFunc("/favicon.ico", s.withGuard(s.handlePublicAsset("icon.ico", "image/x-icon")))
	mux.HandleFunc("/style.css", s.withGuard(s.handleAsset("style.css", "text/css; charset=utf-8")))
	mux.HandleFunc("/app.js", s.withGuard(s.handleAsset("app.js", "application/javascript; charset=utf-8")))
	mux.HandleFunc("/", s.withGuard(s.handleIndex))

	return &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    4096,
	}
}

func (s *Server) onlyLoopback(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := security.ClientIP(r)
		if !security.IsLoopback(ip) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *Server) withGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := security.ClientIP(r)
		ok, status := s.guard.AllowHTTP(ip)
		if !ok {
			http.Error(w, http.StatusText(status), status)
			return
		}
		next(w, r)
	}
}

func extractToken(r *http.Request) string {
	if tok := r.URL.Query().Get("token"); tok != "" {
		return tok
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) isAuthenticated(r *http.Request) bool {
	return s.guard.ValidateToken(extractToken(r))
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(s.webFS, "setup.html")
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.wsMu.Lock()
	connected := s.activeWS != nil
	s.wsMu.Unlock()

	resp := map[string]any{
		"url":       s.PairURL(),
		"ip":        s.localIP,
		"port":      s.port,
		"connected": connected,
		"lockedIP":  s.guard.LockedIP(),
		"wifi":      s.wifi,
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleQRPNG(w http.ResponseWriter, r *http.Request) {
	png, err := qrcode.Encode(s.PairURL(), qrcode.Medium, 320)
	if err != nil {
		http.Error(w, "QR error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

func (s *Server) handleWiFiQRPNG(w http.ResponseWriter, r *http.Request) {
	if !s.wifi.Enabled || s.wifi.QRPayload == "" {
		http.NotFound(w, r)
		return
	}
	png, err := qrcode.Encode(s.wifi.QRPayload, qrcode.Medium, 320)
	if err != nil {
		http.Error(w, "QR error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.ResetSession(); err != nil {
		http.Error(w, "Reset failed", http.StatusInternalServerError)
		return
	}
	s.handleStatus(w, r)
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"ok":true}`))
	s.triggerShutdown()
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	ip := security.ClientIP(r)
	if !s.isAuthenticated(r) {
		s.guard.RecordAuthFailure(ip)
		http.Error(w, "Acesso negado. Escaneie o QR Code no computador.", http.StatusUnauthorized)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    s.guard.Token(),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})

	data, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

func (s *Server) handlePublicAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(s.webFS, name)
		if err != nil {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Write(data)
	}
}

func (s *Server) handleAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAuthenticated(r) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		data, err := fs.ReadFile(s.webFS, name)
		if err != nil {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(data)
	}
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	ip := security.ClientIP(r)
	tok := extractToken(r)

	ok, status := s.guard.AuthenticateAndAcquireWS(ip, tok)
	if !ok {
		http.Error(w, http.StatusText(status), status)
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.guard.ReleaseWS()
		return
	}

	s.wsMu.Lock()
	if s.activeWS != nil {
		_ = s.activeWS.Close()
	}
	s.activeWS = conn
	s.wsMu.Unlock()

	log.Printf("[CtrlQR] Dispositivo conectado: %s", ip)

	defer func() {
		s.wsMu.Lock()
		if s.activeWS == conn {
			s.activeWS = nil
		}
		s.wsMu.Unlock()
		input.ReleaseAll()
		_ = conn.Close()
		s.guard.ReleaseWS()
		log.Printf("[CtrlQR] Dispositivo desconectado: %s", ip)
	}()

	conn.SetReadLimit(maxWSMessageBytes)
	lastDeadline := time.Now()
	_ = conn.SetReadDeadline(lastDeadline.Add(30 * time.Second))

	for {
		msgType, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if now := time.Now(); now.Sub(lastDeadline) > 5*time.Second {
			lastDeadline = now
			_ = conn.SetReadDeadline(now.Add(30 * time.Second))
		}

		// Zero-allocation binary fast path for high-frequency trackpad motion & scroll.
		if msgType == websocket.BinaryMessage {
			kind, dx, dy, valid := ParseBinaryFrame(msg)
			if valid {
				switch kind {
				case 0x01:
					input.MoveMouse(dx, dy)
				case 0x02:
					input.ScrollMouse(dy)
				}
			}
			continue
		}

		var cmd Command
		if err := json.Unmarshal(msg, &cmd); err != nil {
			continue
		}

		if cmd.Type == "shutdown" {
			_ = conn.WriteJSON(Ack{Type: "ack", Action: "shutdown"})
			s.triggerShutdown()
			return
		}

		ackAction := s.dispatch(cmd)
		if cmd.Type == "ping" {
			_ = conn.WriteJSON(Ack{Type: "pong"})
		} else if ackAction != "" {
			_ = conn.WriteJSON(Ack{Type: "ack", Action: ackAction})
		}
	}
}

// ParseBinaryFrame decodes compact binary trackpad frames without allocations.
// 0x01 + int16(dx) + int16(dy) -> mouse move (5 bytes)
// 0x02 + int16(dy)             -> scroll (3 bytes)
func ParseBinaryFrame(msg []byte) (kind byte, dx, dy int32, ok bool) {
	if len(msg) == 5 && msg[0] == 0x01 {
		dx = clamp(int32(int16(binary.BigEndian.Uint16(msg[1:3]))), -400, 400)
		dy = clamp(int32(int16(binary.BigEndian.Uint16(msg[3:5]))), -400, 400)
		return 0x01, dx, dy, true
	}
	if len(msg) == 3 && msg[0] == 0x02 {
		dy = clamp(int32(int16(binary.BigEndian.Uint16(msg[1:3]))), -600, 600)
		return 0x02, 0, dy, true
	}
	return 0, 0, 0, false
}

func (s *Server) dispatch(cmd Command) string {
	switch cmd.Type {
	case "m":
		dx := clamp(cmd.DX, -400, 400)
		dy := clamp(cmd.DY, -400, 400)
		input.MoveMouse(dx, dy)
		return ""
	case "c":
		input.ClickMouse(cmd.Button)
		return "click_" + cmd.Button
	case "md":
		input.MouseDown(cmd.Button)
		return "drag_start"
	case "mu":
		input.MouseUp(cmd.Button)
		return ""
	case "s":
		dy := clamp(cmd.DY, -600, 600)
		input.ScrollMouse(dy)
		return ""
	case "k":
		if executeAction(cmd.Action) {
			return cmd.Action
		}
		return ""
	case "txt":
		if len(cmd.Value) > 0 && len([]rune(cmd.Value)) <= maxTextChars {
			input.TypeText(cmd.Value)
			return "txt"
		}
		return ""
	case "url":
		if openSafeURL(cmd.Value) {
			return "url"
		}
		return ""
	default:
		return ""
	}
}

// ValidateSafeURL strictly validates a user-supplied URL to prevent argument splitting
// or dangerous URI schemes (javascript:, file:, ms-msdt:, etc.).
func ValidateSafeURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLChars {
		return "", false
	}
	// Reject control characters, whitespace, quotes, backticks, and backslashes.
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c <= 0x20 || c == 0x7f || c == '"' || c == '\'' || c == '`' || c == '\\' {
			return "", false
		}
	}
	// If the string already specifies another scheme (e.g. "javascript:", "file:", "ms-msdt:"),
	// do not prepend https:// — let url.Parse reject it.
	if !strings.Contains(raw, "://") {
		if idx := strings.IndexByte(raw, ':'); idx > 0 {
			before := raw[:idx]
			if !strings.ContainsAny(before, "./") {
				return "", false
			}
		}
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", false
	}
	return u.String(), true
}

func openSafeURL(raw string) bool {
	safe, ok := ValidateSafeURL(raw)
	if !ok {
		return false
	}
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", safe).Start()
	case "darwin":
		_ = exec.Command("open", safe).Start()
	default:
		_ = exec.Command("xdg-open", safe).Start()
	}
	return true
}

func executeAction(action string) bool {
	switch action {
	// Slides
	case "slide_next":
		input.KeyTap(input.VKRight)
	case "slide_prev":
		input.KeyTap(input.VKLeft)

	// Media
	case "media_play":
		input.KeyTap(input.VKMediaPlayPause)
	case "vol_up":
		input.KeyTap(input.VKVolumeUp)
	case "vol_down":
		input.KeyTap(input.VKVolumeDown)
	case "vol_mute":
		input.KeyTap(input.VKVolumeMute)
	case "media_next":
		input.KeyTap(input.VKMediaNextTrack)
	case "media_prev":
		input.KeyTap(input.VKMediaPrevTrack)
	case "fullscreen":
		input.KeyTap(input.VKF)
	case "alt_tab":
		input.KeyCombo(input.VKMenu, input.VKTab)

	// System / Stage shortcuts
	case "win_p":
		input.KeyCombo(input.VKLWin, input.VKP)
	case "win_d":
		input.KeyCombo(input.VKLWin, input.VKD)
	case "win_l":
		input.LockWorkStation()

	// D-Pad & Keyboard
	case "enter":
		input.KeyTap(input.VKReturn)
	case "esc":
		input.KeyTap(input.VKEscape)
	case "backspace":
		input.KeyTap(input.VKBack)
	case "space":
		input.KeyTap(input.VKSpace)
	case "up":
		input.KeyTap(input.VKUp)
	case "down":
		input.KeyTap(input.VKDown)
	case "left":
		input.KeyTap(input.VKLeft)
	case "right":
		input.KeyTap(input.VKRight)
	default:
		return false
	}
	return true
}

func clamp(v, min, max int32) int32 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// limitListener bounds simultaneous accepted TCP connections to prevent socket exhaustion.
type limitListener struct {
	net.Listener
	sem chan struct{}
}

type limitConn struct {
	net.Conn
	releaseOnce sync.Once
	sem         chan struct{}
}

func (c *limitConn) Close() error {
	err := c.Conn.Close()
	c.releaseOnce.Do(func() {
		<-c.sem
	})
	return err
}

func (l *limitListener) Accept() (net.Conn, error) {
	l.sem <- struct{}{}
	conn, err := l.Listener.Accept()
	if err != nil {
		<-l.sem
		return nil, err
	}
	return &limitConn{Conn: conn, sem: l.sem}, nil
}

func newLimitListener(ln net.Listener, max int) net.Listener {
	return &limitListener{
		Listener: ln,
		sem:      make(chan struct{}, max),
	}
}

// ListenBound opens two isolated TCP4 listeners on the same port:
// one exclusively on targetIP (e.g., Wi-Fi Direct 192.168.137.1) and one on 127.0.0.1 for /setup.
// Never binds 0.0.0.0, keeping public/other Wi-Fi interfaces completely unreachable.
func ListenBound(targetIP string, port int) ([]net.Listener, int, error) {
	lnTarget, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", targetIP, port))
	if err != nil {
		return nil, 0, err
	}
	actualPort := lnTarget.Addr().(*net.TCPAddr).Port
	listeners := []net.Listener{newLimitListener(lnTarget, maxTCPConnsPerPort)}

	if targetIP != "127.0.0.1" {
		if lnLocal, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", actualPort)); err == nil {
			listeners = append(listeners, newLimitListener(lnLocal, maxTCPConnsPerPort))
		}
	}
	return listeners, actualPort, nil
}
