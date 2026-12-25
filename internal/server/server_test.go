package server

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/brasil1812/CtrlQR/internal/security"
)

func TestValidateSafeURL(t *testing.T) {
	valid := []string{
		"https://youtube.com/watch?v=dQw4w9WgXcQ",
		"http://192.168.1.10:8080/slides",
		"google.com",
		"docs.google.com/presentation/d/123",
	}
	for _, raw := range valid {
		if _, ok := ValidateSafeURL(raw); !ok {
			t.Errorf("expected valid URL %q to be accepted", raw)
		}
	}

	malicious := []string{
		"",
		"   ",
		`http://example.com" & calc.exe`,
		"https://site.com/\x00evil",
		"http://example.com\ncalc.exe",
		"http://example.com with spaces",
		"http://example.com'test",
		"http://example.com`whoami`",
		`http://example.com\..\..\windows\system32\calc.exe`,
		"javascript:alert(1)",
		"file:///C:/Windows/win.ini",
		"ms-msdt:/id",
		"cmd:calc.exe",
		"data:text/html,<script>alert(1)</script>",
		"https://" + strings.Repeat("a", maxURLChars+10) + ".com",
	}
	for _, raw := range malicious {
		if out, ok := ValidateSafeURL(raw); ok {
			t.Errorf("expected malicious URL %q to be rejected, but got %q", raw, out)
		}
	}
}

func TestCheckOrigin(t *testing.T) {
	if !CheckOrigin("", "192.168.137.1:8080") {
		t.Error("expected empty Origin to be allowed")
	}
	if !CheckOrigin("http://192.168.137.1:8080", "192.168.137.1:8080") {
		t.Error("expected exact matching Origin to be allowed")
	}
	if !CheckOrigin("HTTP://192.168.137.1:8080", "192.168.137.1:8080") {
		t.Error("expected case-insensitive scheme/host Origin to be allowed")
	}

	bad := []string{
		"null",
		"http://192.168.137.1.evil.com:8080",
		"http://evil.com",
		"javascript://192.168.137.1:8080",
		"file://192.168.137.1:8080",
		"http://192.168.137.1:9999",
	}
	for _, origin := range bad {
		if CheckOrigin(origin, "192.168.137.1:8080") {
			t.Errorf("expected Origin %q to be rejected", origin)
		}
	}
}

func TestParseBinaryFrame(t *testing.T) {
	// Valid 5-byte move frame with extreme int16 values -> must clamp to [-400, 400]
	move := make([]byte, 5)
	move[0] = 0x01
	binary.BigEndian.PutUint16(move[1:3], uint16(int16(32767)))
	neg := int16(-32768)
	binary.BigEndian.PutUint16(move[3:5], uint16(neg))
	kind, dx, dy, ok := ParseBinaryFrame(move)
	if !ok || kind != 0x01 || dx != 400 || dy != -400 {
		t.Fatalf("unexpected move parse: kind=%d dx=%d dy=%d ok=%v", kind, dx, dy, ok)
	}

	// Valid 3-byte scroll frame -> clamped to [-600, 600]
	scroll := make([]byte, 3)
	scroll[0] = 0x02
	binary.BigEndian.PutUint16(scroll[1:3], uint16(int16(1000)))
	kind, _, dy, ok = ParseBinaryFrame(scroll)
	if !ok || kind != 0x02 || dy != 600 {
		t.Fatalf("unexpected scroll parse: kind=%d dy=%d ok=%v", kind, dy, ok)
	}

	// Malformed frames must never panic and must return ok=false
	badFrames := [][]byte{
		nil,
		{},
		{0x01},
		{0x01, 0x00, 0x01, 0x00},
		{0x02, 0x00},
		{0x99, 0x00, 0x01, 0x00, 0x01},
		make([]byte, 2048),
	}
	for i, bf := range badFrames {
		if _, _, _, ok := ParseBinaryFrame(bf); ok {
			t.Errorf("bad frame #%d unexpectedly accepted", i)
		}
	}
}

func TestHTTPAuthAndCookieInvalidationOnReset(t *testing.T) {
	guard, err := security.NewGuard(5)
	if err != nil {
		t.Fatal(err)
	}
	memFS := fstest.MapFS{
		"index.html": {Data: []byte("<html>ok</html>")},
		"style.css":  {Data: []byte("body{}")},
		"app.js":     {Data: []byte("//js")},
		"setup.html": {Data: []byte("<html>setup</html>")},
		"logo.png":   {Data: []byte("png")},
		"icon.ico":   {Data: []byte("ico")},
	}
	srv := New(guard, memFS, "192.168.137.1", 8080, WiFiInfo{}, nil)
	handler := srv.HTTPServer().Handler

	// 1. Unauthorized without token -> 401
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.137.20:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 2. Authorized with token -> 200 + HttpOnly SameSite=Strict cookie
	req = httptest.NewRequest(http.MethodGet, "/?token="+guard.Token(), nil)
	req.RemoteAddr = "192.168.137.20:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid token, got %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("expected HttpOnly SameSite=Strict cookie, got %+v", cookies)
	}
	sessionCookie := cookies[0]

	// 3. ResetSession rotates token -> old cookie must be rejected (401)
	if err := srv.ResetSession(); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.137.20:12345"
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old cookie to be invalidated after ResetSession, got %d", rec.Code)
	}

	// 4. Loopback-only /setup must reject non-loopback client (403)
	req = httptest.NewRequest(http.MethodGet, "/setup", nil)
	req.RemoteAddr = "192.168.137.20:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected /setup to reject non-loopback IP with 403, got %d", rec.Code)
	}
}

func FuzzParseBinaryFrame(f *testing.F) {
	f.Add([]byte{0x01, 0x00, 0x05, 0xff, 0xfb})
	f.Add([]byte{0x02, 0x00, 0x78})
	f.Add([]byte{})
	f.Add([]byte{0x01, 0x7f, 0xff, 0x80, 0x00})

	f.Fuzz(func(t *testing.T, data []byte) {
		kind, dx, dy, ok := ParseBinaryFrame(data)
		if !ok {
			return
		}
		if kind == 0x01 && (dx < -400 || dx > 400 || dy < -400 || dy > 400) {
			t.Fatalf("move delta out of bounds: dx=%d dy=%d", dx, dy)
		}
		if kind == 0x02 && (dy < -600 || dy > 600) {
			t.Fatalf("scroll delta out of bounds: dy=%d", dy)
		}
	})
}

func FuzzValidateSafeURL(f *testing.F) {
	f.Add("https://example.com")
	f.Add(`http://evil.com" & calc.exe`)
	f.Add("javascript:alert(1)")
	f.Add("file:///C:/Windows/win.ini")

	f.Fuzz(func(t *testing.T, raw string) {
		safe, ok := ValidateSafeURL(raw)
		if !ok {
			return
		}
		if !strings.HasPrefix(safe, "http://") && !strings.HasPrefix(safe, "https://") {
			t.Fatalf("accepted non-http(s) URL: %q", safe)
		}
		if strings.ContainsAny(safe, " \t\r\n\"'`\\\x00") {
			t.Fatalf("accepted dangerous character in URL: %q", safe)
		}
	})
}
