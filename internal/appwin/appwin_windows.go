//go:build windows

package appwin

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
)

// Window manages a standalone chromeless desktop window for CtrlQR's local panel.
type Window struct {
	mu         sync.Mutex
	url        string
	profileDir string
	binaryPath string
}

// New creates a standalone app window controller for the given local URL.
func New(url string) *Window {
	profileDir := filepath.Join(os.TempDir(), fmt.Sprintf("ctrlqr-win-%d", os.Getpid()))
	return &Window{
		url:        url,
		profileDir: profileDir,
		binaryPath: findAppRuntime(),
	}
}

// Open launches (or reopens) the standalone app window without browser tabs or address bar.
func (w *Window) Open() {
	w.mu.Lock()
	bin := w.binaryPath
	url := w.url
	profile := w.profileDir
	w.mu.Unlock()

	if bin != "" {
		_ = os.MkdirAll(profile, 0o755)
		cmd := exec.Command(bin,
			"--app="+url,
			"--window-size=780,620",
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-extensions",
			"--disable-sync",
			"--user-data-dir="+profile,
		)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err == nil {
			return
		}
	}

	// Fallback if neither Edge nor Chrome is installed.
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// Cleanup removes the temporary isolated profile directory on app exit.
func (w *Window) Cleanup() {
	if w == nil {
		return
	}
	w.mu.Lock()
	profile := w.profileDir
	w.mu.Unlock()
	if profile != "" {
		_ = os.RemoveAll(profile)
	}
}

func findAppRuntime() string {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, p := range candidates {
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}
