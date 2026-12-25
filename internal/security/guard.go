package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"
)

// Guard enforces local-network DoS protection, single-session locking,
// per-IP rate limiting, temporary bans, and cryptographic token validation.
type Guard struct {
	mu          sync.Mutex
	token       string
	lockedIP    string
	activeConns int
	maxConns    int
	ipStates    map[string]*ipState
}

type ipState struct {
	tokens     float64
	lastRefill time.Time
	failures   int
	bannedTo   time.Time
}

const (
	rateBurst       = 40.0            // burst HTTP requests allowed per IP (for initial asset load)
	ratePerSecond   = 15.0            // steady-state refill rate per IP
	maxAuthFailures = 5               // bad token attempts before ban
	banDuration     = 5 * time.Minute // temporary ban duration
)

// NewGuard creates a security guard with a fresh 128-bit cryptographic token.
func NewGuard(maxConns int) (*Guard, error) {
	tok, err := generateToken(16)
	if err != nil {
		return nil, err
	}
	return &Guard{
		token:    tok,
		maxConns: maxConns,
		ipStates: make(map[string]*ipState),
	}, nil
}

func generateToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Token returns the active session token.
func (g *Guard) Token() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.token
}

// ValidateToken compares a candidate token in constant time.
func (g *Guard) ValidateToken(candidate string) bool {
	g.mu.Lock()
	tok := g.token
	g.mu.Unlock()
	if len(candidate) != len(tok) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(tok)) == 1
}

// LockedIP returns the IP currently bound to the session (empty if unlocked).
func (g *Guard) LockedIP() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lockedIP
}

// ResetSession unlocks the session and rotates the token so a new phone can pair.
func (g *Guard) ResetSession() (string, error) {
	tok, err := generateToken(16)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.token = tok
	g.lockedIP = ""
	return tok, nil
}

// AllowHTTP checks rate limit, ban list, and session lock for non-localhost clients.
func (g *Guard) AllowHTTP(ip string) (bool, int) {
	if IsLoopback(ip) {
		return true, http.StatusOK
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now()
	st := g.getOrCreateState(ip, now)

	if now.Before(st.bannedTo) {
		return false, http.StatusForbidden
	}

	// Refill token bucket.
	elapsed := now.Sub(st.lastRefill).Seconds()
	st.tokens += elapsed * ratePerSecond
	if st.tokens > rateBurst {
		st.tokens = rateBurst
	}
	st.lastRefill = now

	if st.tokens < 1.0 {
		return false, http.StatusTooManyRequests
	}
	st.tokens -= 1.0

	// If session is already locked to another IP, reject immediately.
	if g.lockedIP != "" && g.lockedIP != ip {
		return false, http.StatusForbidden
	}

	return true, http.StatusOK
}

// RecordAuthFailure tracks bad token attempts and bans abusive IPs.
func (g *Guard) RecordAuthFailure(ip string) {
	if IsLoopback(ip) {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	st := g.getOrCreateState(ip, now)
	st.failures++
	if st.failures >= maxAuthFailures {
		st.bannedTo = now.Add(banDuration)
		st.failures = 0
	}
}

// AcquireWS attempts to bind the single-session lock and connection slot for a WebSocket client.
func (g *Guard) AcquireWS(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.activeConns >= g.maxConns {
		return false
	}
	if !IsLoopback(ip) {
		if g.lockedIP == "" {
			g.lockedIP = ip
		} else if g.lockedIP != ip {
			return false
		}
	}
	g.activeConns++
	return true
}

// ReleaseWS frees a WebSocket connection slot.
func (g *Guard) ReleaseWS() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.activeConns > 0 {
		g.activeConns--
	}
}

func (g *Guard) getOrCreateState(ip string, now time.Time) *ipState {
	st, ok := g.ipStates[ip]
	if !ok {
		st = &ipState{
			tokens:     rateBurst,
			lastRefill: now,
		}
		g.ipStates[ip] = st
	}
	return st
}

// ClientIP extracts the host IP from r.RemoteAddr.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// IsLoopback returns true if ip is 127.0.0.1 or ::1.
func IsLoopback(ip string) bool {
	parsed := net.ParseIP(ip)
	return parsed != nil && parsed.IsLoopback()
}
