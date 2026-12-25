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
	"syscall"
	"time"

	"github.com/brasil1812/CtrlQR/internal/hotspot"
	"github.com/brasil1812/CtrlQR/internal/netutil"
	"github.com/brasil1812/CtrlQR/internal/security"
	"github.com/brasil1812/CtrlQR/internal/server"
	"github.com/brasil1812/CtrlQR/web"
	qrcode "github.com/skip2/go-qrcode"
)

const version = "0.0.4"

func main() {
	portFlag := flag.Int("port", 0, "Porta TCP (0 = porta aleatoria)")
	lanMode := flag.Bool("lan", false, "Usar a rede Wi-Fi/LAN atual em vez de criar rede Wi-Fi Direct")
	noBrowser := flag.Bool("no-browser", false, "Nao abrir a tela de QR Code no navegador local")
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
		fmt.Println("[CtrlQR] Criando rede Wi-Fi Direct temporaria no PC...")
		ap, err := hotspot.Start()
		if err != nil {
			fmt.Printf("[CtrlQR] Aviso: Wi-Fi Direct indisponivel (%v). Usando modo mesma rede (LAN).\n", err)
			bindIP = netutil.PreferredLocalIP()
		} else {
			apSession = ap
			defer apSession.Stop()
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
		log.Fatalf("Erro ao abrir porta em %s: %v", bindIP, err)
	}

	srv := server.New(guard, web.Assets, bindIP, actualPort, wifiInfo)
	httpSrv := srv.HTTPServer()

	fmt.Println("================================================")
	fmt.Printf("  CtrlQR v%s — Controle Remoto Local\n", version)
	fmt.Println("================================================")
	if wifiInfo.Enabled {
		fmt.Println("  Modo            : Wi-Fi Direct (Isolado)")
		fmt.Printf("  Rede Wi-Fi      : %s\n", wifiInfo.SSID)
		fmt.Printf("  Senha Wi-Fi     : %s\n", wifiInfo.Passphrase)
	} else {
		fmt.Println("  Modo            : Mesma Rede (LAN)")
	}
	fmt.Printf("  Link do celular : %s\n", srv.PairURL())
	fmt.Printf("  Painel local PC : %s\n", srv.SetupURL())
	fmt.Println("  Pressione Ctrl+C para encerrar.")
	fmt.Println("================================================")

	if wifiInfo.Enabled {
		fmt.Println("\n[1] Escaneie para conectar no Wi-Fi do PC:")
		if qr, err := qrcode.New(wifiInfo.QRPayload, qrcode.Low); err == nil {
			fmt.Println(qr.ToSmallString(false))
		}
		fmt.Println("[2] Depois escaneie para abrir o controle remoto:")
	}
	if qr, err := qrcode.New(srv.PairURL(), qrcode.Low); err == nil {
		fmt.Println(qr.ToSmallString(false))
	}

	for _, ln := range listeners {
		go func(l net.Listener) {
			if err := httpSrv.Serve(l); err != nil && err.Error() != "http: Server closed" {
				log.Printf("Erro no listener %s: %v", l.Addr(), err)
			}
		}(ln)
	}

	if !*noBrowser {
		openBrowser(srv.SetupURL())
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	fmt.Println("\n[CtrlQR] Encerrando servidor e desligando Wi-Fi temporario...")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	if apSession != nil {
		apSession.Stop()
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
