package security

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestGuardTokenAndSessionLock(t *testing.T) {
	g, err := NewGuard(2)
	if err != nil {
		t.Fatalf("NewGuard failed: %v", err)
	}

	if !g.ValidateToken(g.Token()) {
		t.Fatal("expected valid token to pass")
	}
	if g.ValidateToken("wrong-token") {
		t.Fatal("expected invalid token to fail")
	}

	// First device locks the session atomically.
	ok, status := g.AuthenticateAndAcquireWS("192.168.1.50", g.Token())
	if !ok || status != http.StatusOK {
		t.Fatalf("expected first client to acquire WS, got ok=%v status=%d", ok, status)
	}
	if g.LockedIP() != "192.168.1.50" {
		t.Fatalf("expected lockedIP 192.168.1.50, got %s", g.LockedIP())
	}

	// Second device must be rejected even with valid token.
	ok, status = g.AuthenticateAndAcquireWS("192.168.1.99", g.Token())
	if ok || status != http.StatusForbidden {
		t.Fatalf("expected second client IP to be rejected with 403, got ok=%v status=%d", ok, status)
	}
	ok, status = g.AllowHTTP("192.168.1.99")
	if ok || status != http.StatusForbidden {
		t.Fatalf("expected 403 for locked-out IP, got ok=%v status=%d", ok, status)
	}

	// ResetSession unlocks and rotates token.
	oldTok := g.Token()
	newTok, err := g.ResetSession()
	if err != nil {
		t.Fatalf("ResetSession failed: %v", err)
	}
	if newTok == oldTok {
		t.Fatal("expected token to rotate on reset")
	}
	if g.LockedIP() != "" {
		t.Fatalf("expected lockedIP to be empty after reset, got %s", g.LockedIP())
	}
	g.ReleaseWS()
}

func TestGuardAuthFailureBan(t *testing.T) {
	g, err := NewGuard(2)
	if err != nil {
		t.Fatalf("NewGuard failed: %v", err)
	}

	attacker := "192.168.1.200"
	for i := 0; i < maxAuthFailures; i++ {
		g.RecordAuthFailure(attacker)
	}

	ok, status := g.AllowHTTP(attacker)
	if ok || status != http.StatusForbidden {
		t.Fatalf("expected attacker IP to be banned with 403, got ok=%v status=%d", ok, status)
	}
	ok, status = g.AuthenticateAndAcquireWS(attacker, g.Token())
	if ok || status != http.StatusForbidden {
		t.Fatalf("expected banned attacker to be blocked on WS even with valid token, got ok=%v status=%d", ok, status)
	}
}

func TestGuardConcurrentSingleSessionRace(t *testing.T) {
	g, err := NewGuard(5)
	if err != nil {
		t.Fatalf("NewGuard failed: %v", err)
	}
	tok := g.Token()

	const racers = 50
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners := make(map[string]int)

	start := make(chan struct{})
	for i := 0; i < racers; i++ {
		ip := fmt.Sprintf("192.168.137.%d", 10+i)
		wg.Add(1)
		go func(clientIP string) {
			defer wg.Done()
			<-start
			if ok, _ := g.AuthenticateAndAcquireWS(clientIP, tok); ok {
				mu.Lock()
				winners[clientIP]++
				mu.Unlock()
				g.ReleaseWS()
			}
		}(ip)
	}
	close(start)
	wg.Wait()

	if len(winners) != 1 {
		t.Fatalf("expected exactly 1 IP to win single-session lock under concurrency, got %d: %v", len(winners), winners)
	}
}

func TestGuardIPTableBounded(t *testing.T) {
	g, err := NewGuard(5)
	if err != nil {
		t.Fatalf("NewGuard failed: %v", err)
	}

	for i := 0; i < maxTrackedIPs+200; i++ {
		ip := fmt.Sprintf("10.0.%d.%d", i/256, i%256)
		g.AllowHTTP(ip)
	}

	if count := g.TrackedIPCount(); count > maxTrackedIPs {
		t.Fatalf("ipStates exceeded cap: got %d, max %d", count, maxTrackedIPs)
	}
}

func TestClientIPNormalization(t *testing.T) {
	cases := []struct {
		remote string
		want   string
	}{
		{"192.168.137.10:54321", "192.168.137.10"},
		{"[::1]:54321", "::1"},
		{"127.0.0.1:8080", "127.0.0.1"},
		{"192.168.1.5", "192.168.1.5"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = tc.remote
		if got := ClientIP(req); got != tc.want {
			t.Errorf("ClientIP(%q) = %q, want %q", tc.remote, got, tc.want)
		}
	}
}
