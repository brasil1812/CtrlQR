package security

import (
	"net/http"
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

	// First device locks the session.
	if !g.AcquireWS("192.168.1.50") {
		t.Fatal("expected first client to acquire WS")
	}
	if g.LockedIP() != "192.168.1.50" {
		t.Fatalf("expected lockedIP 192.168.1.50, got %s", g.LockedIP())
	}

	// Second device must be rejected.
	if g.AcquireWS("192.168.1.99") {
		t.Fatal("expected second client IP to be rejected")
	}
	ok, status := g.AllowHTTP("192.168.1.99")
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
}
