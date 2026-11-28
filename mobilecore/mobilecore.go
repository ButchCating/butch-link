// Package mobilecore exposes the Butch Link Go engine for Android and iOS via gomobile bind.
package mobilecore

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"antigravity-link/internal/config"
	"antigravity-link/internal/tunnel"
	"antigravity-link/internal/ui"
)

const uiAddr = "127.0.0.1:18088"

// TunnelCallback receives real-time tunnel state transitions on Android/iOS.
type TunnelCallback interface {
	OnTunnelStateChanged(state string, httpPort int, socksPort int)
}

var (
	mu     sync.Mutex
	mgr    *tunnel.Manager
	uiSrv  *http.Server
	uiLn   net.Listener
	active bool
)

// Start initializes the Go core + embedded local Web UI server for the mobile app.
// Returns the local UI URL ("http://127.0.0.1:18088"), or "ERR:<reason>" on failure.
func Start(dataDir string, cb TunnelCallback) string {
	mu.Lock()
	defer mu.Unlock()

	if active && uiSrv != nil {
		return "http://" + uiAddr
	}

	if dataDir != "" {
		config.SetCustomDir(dataDir)
	}

	cfg := config.Load()
	// Mobile uses native OS VPN tunnel; skip desktop onboarding modal.
	if !cfg.ProxyModeChosen {
		cfg.ProxyModeChosen = true
		cfg.SetSystemProxy = true
		_ = config.Save(cfg)
	}

	m := tunnel.NewManager(cfg)
	if cb != nil {
		m.SetStateChangeCallback(func(st tunnel.State) {
			c := m.GetConfig()
			cb.OnTunnelStateChanged(string(st), c.LocalHTTPPort, c.LocalSocksPort)
		})
	}

	ln, err := net.Listen("tcp", uiAddr)
	if err != nil {
		return fmt.Sprintf("ERR:listen %s: %v", uiAddr, err)
	}

	srv := &http.Server{
		Handler: ui.NewServer(m, func() {}, func() {
			m.Stop()
		}).Handler(),
	}

	mgr = m
	uiSrv = srv
	uiLn = ln
	active = true

	go func() {
		_ = srv.Serve(ln)
	}()

	return "http://" + uiAddr
}

// StartProxyOnly starts only the SSH tunnel + local HTTP/SOCKS5 listeners without the UI server.
// Designed for iOS NEPacketTunnelProvider (low-memory Network Extension process).
// Returns "127.0.0.1:<httpPort>" on success, or "ERR:<reason>" on failure.
func StartProxyOnly(dataDir string) string {
	mu.Lock()
	defer mu.Unlock()

	if dataDir != "" {
		config.SetCustomDir(dataDir)
	}

	if mgr != nil {
		mgr.Stop()
	}

	cfg := config.Load()
	m := tunnel.NewManager(cfg)
	mgr = m

	if err := m.Start(); err != nil {
		return "ERR:" + err.Error()
	}
	c := m.GetConfig()
	return fmt.Sprintf("127.0.0.1:%d", c.LocalHTTPPort)
}

// Connect starts the SSH tunnel using the currently configured active node.
func Connect() error {
	mu.Lock()
	m := mgr
	mu.Unlock()
	if m == nil {
		return fmt.Errorf("core not started")
	}
	return m.Start()
}

// Disconnect stops the SSH tunnel while keeping the local UI server running.
func Disconnect() {
	mu.Lock()
	m := mgr
	mu.Unlock()
	if m != nil {
		m.Stop()
	}
}

// Stop shuts down both the SSH tunnel and the local UI server.
func Stop() {
	mu.Lock()
	m := mgr
	srv := uiSrv
	ln := uiLn
	mgr = nil
	uiSrv = nil
	uiLn = nil
	active = false
	mu.Unlock()

	if m != nil {
		m.Stop()
	}
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
}

// GetState returns the current tunnel state ("disconnected", "connecting", "connected", "reconnecting", "error").
func GetState() string {
	mu.Lock()
	m := mgr
	mu.Unlock()
	if m == nil {
		return string(tunnel.StateDisconnected)
	}
	return string(m.Status().State)
}

// GetHTTPPort returns the configured local HTTP proxy port (default 10809).
func GetHTTPPort() int {
	mu.Lock()
	m := mgr
	mu.Unlock()
	if m == nil {
		return 10809
	}
	return m.GetConfig().LocalHTTPPort
}

// GetSocksPort returns the configured local SOCKS5 proxy port (default 10808).
func GetSocksPort() int {
	mu.Lock()
	m := mgr
	mu.Unlock()
	if m == nil {
		return 10808
	}
	return m.GetConfig().LocalSocksPort
}
