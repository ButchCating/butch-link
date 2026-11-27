package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"antigravity-link/internal/config"
	"antigravity-link/internal/sysproxy"
	"antigravity-link/internal/tray"
	"antigravity-link/internal/tunnel"
	"antigravity-link/internal/ui"
	"antigravity-link/internal/window"
)

const uiAddr = "127.0.0.1:18088"

func main() {
	noWindow := flag.Bool("no-window", false, "start silently in system tray without opening window")
	flag.Parse()

	uiURL := "http://" + uiAddr

	ln, err := net.Listen("tcp", uiAddr)
	if err != nil {
		if !*noWindow {
			_, _ = http.Get(uiURL + "/api/show")
		}
		return
	}

	cfg := config.Load()
	// Recover cleanly if a previous crash left system proxy pointing at our own ports
	sysproxy.CleanIfPointingTo(cfg.LocalHTTPPort, cfg.LocalSocksPort)

	mgr := tunnel.NewManager(cfg)

	openWin := func() {
		window.Open(uiURL)
	}

	var srv *http.Server
	var quitOnce sync.Once
	quitApp := func() {
		quitOnce.Do(func() {
			mgr.Stop()
			if srv != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
				_ = srv.Shutdown(ctx)
				cancel()
			}
			tray.Quit()
		})
	}

	// Ensure OS termination signals cleanly restore system proxy before exit
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		quitApp()
	}()

	srv = &http.Server{
		Handler: ui.NewServer(mgr, openWin, quitApp).Handler(),
	}

	go func() {
		fmt.Printf("Butch Link running at %s\n", uiURL)
		_ = srv.Serve(ln)
	}()

	if !*noWindow {
		go func() {
			time.Sleep(350 * time.Millisecond)
			openWin()
		}()
	}

	tray.Run(mgr, tray.Callbacks{
		OnOpenWindow: openWin,
		OnQuit:       quitApp,
	})
}
