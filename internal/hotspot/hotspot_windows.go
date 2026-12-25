//go:build windows

package hotspot

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Session represents an active Windows Wi-Fi Direct Legacy SoftAP.
type Session struct {
	SSID       string
	Passphrase string
	IP         string

	mu    sync.Mutex
	cmd   *exec.Cmd
	stdin io.WriteCloser
}

const psScript = `
$ErrorActionPreference = 'Stop'
$ssid = $env:CTRLQR_SSID
$pass = $env:CTRLQR_PASS

[void][Windows.Devices.WiFiDirect.WiFiDirectAdvertisementPublisher, Windows.Devices.WiFiDirect, ContentType=WindowsRuntime]
[void][Windows.Security.Credentials.PasswordCredential, Windows.Security.Credentials, ContentType=WindowsRuntime]

$pub = New-Object Windows.Devices.WiFiDirect.WiFiDirectAdvertisementPublisher
$pub.Advertisement.IsAutonomousGroupOwnerEnabled = $true
$pub.Advertisement.LegacySettings.IsEnabled = $true
$pub.Advertisement.LegacySettings.Ssid = $ssid

$cred = New-Object Windows.Security.Credentials.PasswordCredential
$cred.Password = $pass
$pub.Advertisement.LegacySettings.Passphrase = $cred

$pub.Start()

$ip = ''
for ($i = 0; $i -lt 30; $i++) {
    Start-Sleep -Milliseconds 250
    if ($pub.Status -eq 'Started') {
        $ifaces = [System.Net.NetworkInformation.NetworkInterface]::GetAllNetworkInterfaces() | Where-Object {
            $_.Description -like '*Wi-Fi Direct*' -and $_.OperationalStatus -eq 'Up'
        }
        foreach ($nic in $ifaces) {
            foreach ($u in $nic.GetIPProperties().UnicastAddresses) {
                $addr = $u.Address.IPAddressToString
                if ($addr -match '^\d+\.\d+\.\d+\.\d+$' -and -not $addr.StartsWith('169.254.')) {
                    $ip = $addr
                    break
                }
            }
            if ($ip -ne '') { break }
        }
        if ($ip -ne '') { break }
    } elseif ($pub.Status -eq 'Aborted') {
        Write-Output 'ERROR Aborted'
        [Console]::Out.Flush()
        exit 1
    }
}

if ($ip -eq '') {
    if ($pub.Status -eq 'Started') {
        $ip = '192.168.137.1'
    } else {
        Write-Output "ERROR Status=$($pub.Status)"
        [Console]::Out.Flush()
        $pub.Stop()
        exit 1
    }
}

Write-Output "READY $ip"
[Console]::Out.Flush()

try {
    while ($null -ne ($line = [Console]::In.ReadLine())) {
        if ($line -eq 'STOP') { break }
    }
} finally {
    try { $pub.Stop() } catch {}
}
`

// Start creates a temporary Windows Wi-Fi Direct SoftAP without requiring Admin privileges.
func Start() (*Session, error) {
	ssid, err := randomSSID()
	if err != nil {
		return nil, err
	}
	pass, err := randomPassphrase(10)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(cmd.Environ(),
		"CTRLQR_SSID="+ssid,
		"CTRLQR_PASS="+pass,
	)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start Wi-Fi Direct helper: %w", err)
	}

	readyCh := make(chan string, 1)
	errCh := make(chan error, 1)

	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "READY ") {
				readyCh <- strings.TrimSpace(strings.TrimPrefix(line, "READY "))
				return
			}
			if strings.HasPrefix(line, "ERROR ") {
				errCh <- errors.New(strings.TrimPrefix(line, "ERROR "))
				return
			}
		}
		errCh <- errors.New("Wi-Fi Direct helper exited unexpectedly")
	}()

	select {
	case ip := <-readyCh:
		return &Session{
			SSID:       ssid,
			Passphrase: pass,
			IP:         ip,
			cmd:        cmd,
			stdin:      stdin,
		}, nil
	case err := <-errCh:
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		return nil, err
	case <-time.After(10 * time.Second):
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		return nil, errors.New("timeout waiting for Wi-Fi Direct AP")
	}
}

// Stop tears down the temporary Wi-Fi Direct SoftAP cleanly.
func (s *Session) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stdin != nil {
		_, _ = io.WriteString(s.stdin, "STOP\n")
		_ = s.stdin.Close()
		s.stdin = nil
	}
	if s.cmd != nil && s.cmd.Process != nil {
		done := make(chan struct{})
		go func() {
			_ = s.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = s.cmd.Process.Kill()
		}
		s.cmd = nil
	}
}

// WiFiQRPayload returns the standard WIFI QR code string for native camera scanning.
func (s *Session) WiFiQRPayload() string {
	return fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;;", escapeWiFiField(s.SSID), escapeWiFiField(s.Passphrase))
}

func escapeWiFiField(v string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`)
	return r.Replace(v)
}

func randomSSID() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(9000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("CtrlQR-%04d", 1000+n.Int64()), nil
}

func randomPassphrase(length int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"
	out := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out), nil
}
