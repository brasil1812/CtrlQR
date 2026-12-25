package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/brasil1812/CtrlQR/internal/netutil"
	"github.com/brasil1812/CtrlQR/internal/security"
	"github.com/brasil1812/CtrlQR/internal/server"
	"github.com/brasil1812/CtrlQR/web"
	qrcode "github.com/skip2/go-qrcode"
)

const version = "0.0.2"

func main() {
	portFlag := flag.Int("port", 0, "Porta TCP (0 = porta aleatoria)")
	noBrowser := flag.Bool("no-browser", false, "Nao abrir a tela de QR Code no navegador local")
	flag.Parse()

	guard, err := security.NewGuard(5)
	if err != nil {
		log.Fatalf("Erro ao gerar token de seguranca: %v", err)
	}

	ln, actualPort, err := server.Listen(*portFlag)
	if err != nil {
		log.Fatalf("Erro ao abrir porta: %v", err)
	}

	localIP := netutil.PreferredLocalIP()
	srv := server.New(guard, web.Assets, localIP, actualPort)
	httpSrv := srv.HTTPServer()

	fmt.Println("========================================")
	fmt.Printf("  CtrlQR v%s — Controle Remoto Local\n", version)
	fmt.Println("========================================")
	fmt.Printf("  Link do celular : %s\n", srv.PairURL())
	fmt.Printf("  Painel local PC : %s\n", srv.SetupURL())
	fmt.Println("  Pressione Ctrl+C para encerrar.")
	fmt.Println("========================================")

	if qr, err := qrcode.New(srv.PairURL(), qrcode.Low); err == nil {
		fmt.Println(qr.ToSmallString(false))
	}

	go func() {
		if err := httpSrv.Serve(ln); err != nil && err.Error() != "http: Server closed" {
			log.Fatalf("Erro no servidor HTTP: %v", err)
		}
	}()

	if !*noBrowser {
		openBrowser(srv.SetupURL())
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	fmt.Println("\n[CtrlQR] Encerrando servidor...")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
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
