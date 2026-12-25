package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/brasil1812/CtrlQR/internal/hotspot"
	"github.com/brasil1812/CtrlQR/internal/netutil"
	"github.com/brasil1812/CtrlQR/internal/security"
	"github.com/brasil1812/CtrlQR/internal/server"
	"github.com/brasil1812/CtrlQR/internal/tray"
	"github.com/brasil1812/CtrlQR/web"
)

const version = "0.0.5"

func main() {
	portFlag := flag.Int("port", 0, "Porta TCP (0 = porta aleatoria)")
	lanMode := flag.Bool("lan", false, "Usar a rede Wi-Fi/LAN atual em vez de criar rede Wi-Fi Direct")
	noBrowser := flag.Bool("no-browser", false, "Nao abrir a tela de QR Code no navegador local")
	noTray := flag.Bool("no-tray", false, "Desativar icone na bandeja do sistema")
	flag.Parse()

	guard, err := security.NewGuard(5)
	if err != nil {
		log.Fatalf("Erro ao gerar token de seguranca: %v", err)
	}

	var (
		apSession *hotspot.Session
		wifiInfo  server.WiFiInfo
		bindIP    string
	)

	if !*lanMode {
		ap, err := hotspot.Start()
		if err != nil {
			bindIP = netutil.PreferredLocalIP()
		} else {
			apSession = ap
			bindIP = ap.IP
			wifiInfo = server.WiFiInfo{
				Enabled:    true,
				SSID:       ap.SSID,
				Passphrase: ap.Passphrase,
				QRPayload:  ap.WiFiQRPayload(),
			}
		}
	} else {
		bindIP = netutil.PreferredLocalIP()
	}

	listeners, actualPort, err := server.ListenBound(bindIP, *portFlag)
	if err != nil {
		if apSession != nil {
			apSession.Stop()
		}
		log.Fatalf("Erro ao abrir porta em %s: %v", bindIP, err)
	}

	stopCh := make(chan struct{})
	var stopOnce sync.Once
	requestShutdown := func() {
		stopOnce.Do(func() {
			close(stopCh)
		})
	}

	srv := server.New(guard, web.Assets, bindIP, actualPort, wifiInfo, requestShutdown)
	httpSrv := srv.HTTPServer()

	for _, ln := range listeners {
		go func(l net.Listener) {
			if err := httpSrv.Serve(l); err != nil && err.Error() != "http: Server closed" {
				log.Printf("Erro no listener %s: %v", l.Addr(), err)
			}
		}(ln)
	}

	var trayIcon *tray.Tray
	if !*noTray {
		tooltip := fmt.Sprintf("CtrlQR v%s — Controle Remoto Local", version)
		trayIcon = tray.Start(tooltip, tray.Callbacks{
			OnOpen: func() {
				openBrowser(srv.SetupURL())
			},
			OnReset: func() {
				_ = srv.ResetSession()
			},
			OnQuit: requestShutdown,
		})
	}

	if !*noBrowser {
		openBrowser(srv.SetupURL())
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case <-sigCh:
	case <-stopCh:
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	if apSession != nil {
		apSession.Stop()
	}
	if trayIcon != nil {
		trayIcon.Quit()
	}
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
