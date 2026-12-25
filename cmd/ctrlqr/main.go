package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/brasil1812/CtrlQR/internal/appwin"
	"github.com/brasil1812/CtrlQR/internal/hotspot"
	"github.com/brasil1812/CtrlQR/internal/input"
	"github.com/brasil1812/CtrlQR/internal/netutil"
	"github.com/brasil1812/CtrlQR/internal/security"
	"github.com/brasil1812/CtrlQR/internal/server"
	"github.com/brasil1812/CtrlQR/internal/singleinstance"
	"github.com/brasil1812/CtrlQR/internal/tray"
	"github.com/brasil1812/CtrlQR/web"
)

const version = "0.0.10"

func main() {
	portFlag := flag.Int("port", 0, "Porta TCP (0 = porta aleatoria)")
	lanMode := flag.Bool("lan", false, "Usar a rede Wi-Fi/LAN atual em vez de criar rede Wi-Fi Direct")
	noWindow := flag.Bool("no-window", false, "Iniciar apenas na bandeja sem abrir a janela inicial")
	noTray := flag.Bool("no-tray", false, "Desativar icone na bandeja do sistema")
	flag.Parse()

	// Prevent duplicate instances from colliding on Wi-Fi Direct and tray icons.
	instLock, ok := singleinstance.Acquire(`Local\CtrlQR_SingleInstance_Mutex`)
	if !ok {
		return
	}
	defer instLock.Release()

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
	win := appwin.New(srv.SetupURL())
	defer win.Cleanup()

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
		trayIcon = tray.Start(tooltip, web.IconICO, tray.Callbacks{
			OnOpen: func() {
				win.Open()
			},
			OnReset: func() {
				_ = srv.ResetSession()
			},
			OnQuit: requestShutdown,
		})
	}

	if !*noWindow {
		win.Open()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case <-sigCh:
	case <-stopCh:
	}

	input.ReleaseAll()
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
