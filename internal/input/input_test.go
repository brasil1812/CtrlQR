//go:build windows && amd64

package input

import (
	"testing"
	"unsafe"
)

func TestWin32InputStructSizes(t *testing.T) {
	if sz := unsafe.Sizeof(inputUnion{}); sz != 40 {
		t.Fatalf("expected inputUnion size 40 on amd64, got %d", sz)
	}
	if sz := unsafe.Sizeof(keyInputUnion{}); sz != 40 {
		t.Fatalf("expected keyInputUnion size 40 on amd64, got %d", sz)
	}
}

func TestHeldButtonTrackingAndReleaseAll(t *testing.T) {
	// Ensure clean baseline
	ReleaseAll()
	if HeldButtonCount() != 0 {
		t.Fatalf("expected 0 held buttons initially, got %d", HeldButtonCount())
	}

	// Simulate tracking a held button without clicking the user's desktop,
	// then verify ReleaseAll clears tracked state.
	heldMu.Lock()
	heldButtons["left"] = true
	heldMu.Unlock()

	if HeldButtonCount() != 1 {
		t.Fatalf("expected 1 held button, got %d", HeldButtonCount())
	}

	ReleaseAll()
	if HeldButtonCount() != 0 {
		t.Fatalf("expected 0 held buttons after ReleaseAll, got %d", HeldButtonCount())
	}
}
