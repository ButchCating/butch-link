package tunnel

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-link/internal/applaunch"
	"antigravity-link/internal/config"
	"antigravity-link/internal/rules"
	"antigravity-link/internal/sysproxy"
	"golang.org/x/crypto/ssh"
)

type State string

const (
	StateDisconnected State = "disconnected"
	StateConnecting   State = "connecting"
	StateConnected    State = "connected"
	StateReconnecting State = "reconnecting"
	StateError        State = "error"
)

type LogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type ConnRecord struct {
	Time   string `json:"time"`
	Target string `json:"target"`
	Action string `json:"action"`
	Rule   string `json:"rule"`
}

type ServerPing struct {
	ID        string `json:"id"`
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

type Status struct {
	State           State        `json:"state"`
	LastError       string       `json:"last_error"`
	ConnectedAt     int64        `json:"connected_at"`
	ActiveConns     int64        `json:"active_conns"`
	BytesUp         int64        `json:"bytes_up"`
	BytesDown       int64        `json:"bytes_down"`
	SocksAddr       string       `json:"socks_addr"`
	HTTPAddr        string       `json:"http_addr"`
	RoutingMode     string       `json:"routing_mode"`
	ActiveName      string       `json:"active_server_name"`
	ActiveLatencyMs int64        `json:"active_latency_ms"`
	LastRuleName    string       `json:"last_rule_name"`
	Logs            []LogEntry   `json:"logs"`
	RecentConns     []ConnRecord `json:"recent_conns"`
}

type EndpointResult struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	OK        bool   `json:"ok"`
	Status    int    `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

type Manager struct {
	mu              sync.RWMutex
	cfg             config.Config
	ruleEngine      *rules.Engine
	state           State
	lastError       string
	connectedAt     time.Time
	activeLatencyMs int64
	lastRuleName    string
	client          *ssh.Client            // active default server SSH client
	pinnedClients map[string]*ssh.Client // on-demand SSH clients for pinned host routes
	pinnedMu      sync.Mutex
	reconnectCh   chan struct{}
	socksLn       net.Listener
	httpLn        net.Listener
	cancel        context.CancelFunc
	logs          []LogEntry
	recentConns   []ConnRecord
	onStateChange func(State)

	activeConns      atomic.Int64
	bytesUp          atomic.Int64
	bytesDown        atomic.Int64
	sysProxyOn       bool
	autoLaunchedOnce bool
}

func NewManager(cfg config.Config) *Manager {
	cfg.Normalize()
	return &Manager{
		cfg:           cfg,
		ruleEngine:    rules.NewEngine(cfg),
		state:         StateDisconnected,
		pinnedClients: make(map[string]*ssh.Client),
		reconnectCh:   make(chan struct{}, 1),
		logs:          make([]LogEntry, 0, 128),
		recentConns:   make([]ConnRecord, 0, 40),
	}
}

func (m *Manager) SetStateChangeCallback(fn func(State)) {
	m.mu.Lock()
	m.onStateChange = fn
	m.mu.Unlock()
}

func (m *Manager) notifyState(st State) {
	m.mu.RLock()
	fn := m.onStateChange
	m.mu.RUnlock()
	if fn != nil {
		go fn(st)
	}
}

func (m *Manager) UpdateConfig(cfg config.Config) {
	cfg.Normalize()
	m.mu.Lock()
	oldHP, oldSP := m.cfg.LocalHTTPPort, m.cfg.LocalSocksPort
	m.cfg = cfg
	m.ruleEngine = rules.NewEngine(cfg)
	st := m.state
	running := m.cancel != nil
	wasSysProxy := m.sysProxyOn
	wantSysProxy := cfg.SetSystemProxy
	hp, sp := cfg.LocalHTTPPort, cfg.LocalSocksPort
	portsChanged := running && (oldHP != hp || oldSP != sp)
	if !portsChanged {
		if running && wantSysProxy && !wasSysProxy {
			m.sysProxyOn = true
		} else if (!running || !wantSysProxy) && wasSysProxy {
			m.sysProxyOn = false
		}
	}
	m.mu.Unlock()

	if portsChanged {
		m.log("info", "本地端口已变更为 HTTP:%d / SOCKS5:%d，正在平滑重启监听...", hp, sp)
		go func() {
			m.Stop()
			_ = m.Start()
		}()
		return
	}

	if running && wantSysProxy && !wasSysProxy {
		if err := sysproxy.Enable(hp, sp); err != nil {
			m.log("error", "开启系统代理失败: %v", err)
		} else {
			m.log("info", "已开启系统代理 (HTTP/HTTPS:127.0.0.1:%d)", hp)
		}
	} else if (!running || !wantSysProxy) && wasSysProxy {
		_ = sysproxy.Disable()
		m.log("info", "已关闭系统代理")
	}

	m.notifyState(st)
	m.log("info", "配置与分流规则已更新（模式: %s）", cfg.RoutingMode)
}

func (m *Manager) SwitchServer(serverID string) error {
	m.mu.Lock()
	node := m.cfg.FindServer(serverID)
	if node == nil {
		m.mu.Unlock()
		return errors.New("未找到指定的服务器节点")
	}
	wasRunning := m.cancel != nil
	m.cfg.ActiveServerID = node.ID
	m.cfg.Normalize()
	m.ruleEngine = rules.NewEngine(m.cfg)
	cfgCopy := m.cfg
	m.mu.Unlock()

	_ = config.Save(cfgCopy)
	m.log("info", "已切换主节点为: %s (%s:%d)", node.Name, node.Host, node.Port)

	if wasRunning {
		m.Stop()
		return m.Start()
	}
	m.notifyState(m.Status().State)
	return nil
}

func (m *Manager) GetConfig() config.Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

func (m *Manager) log(level, format string, args ...any) {
	entry := LogEntry{
		Time:    time.Now().Format("15:04:05"),
		Level:   level,
		Message: fmt.Sprintf(format, args...),
	}
	m.mu.Lock()
	m.logs = append(m.logs, entry)
	if len(m.logs) > 120 {
		m.logs = m.logs[len(m.logs)-120:]
	}
	m.mu.Unlock()
}

func (m *Manager) recordConn(target string, action rules.Action, ruleName, rule string) {
	rec := ConnRecord{
		Time:   time.Now().Format("15:04:05"),
		Target: target,
		Action: string(action),
		Rule:   rule,
	}
	m.mu.Lock()
	m.recentConns = append(m.recentConns, rec)
	if len(m.recentConns) > 30 {
		m.recentConns = m.recentConns[len(m.recentConns)-30:]
	}
	changed := false
	if ruleName != "" && ruleName != m.lastRuleName {
		m.lastRuleName = ruleName
		changed = true
	}
	st := m.state
	m.mu.Unlock()
	if changed {
		m.notifyState(st)
	}
}

func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	logsCopy := make([]LogEntry, len(m.logs))
	copy(logsCopy, m.logs)
	connsCopy := make([]ConnRecord, len(m.recentConns))
	copy(connsCopy, m.recentConns)
	var connAt int64
	if !m.connectedAt.IsZero() && m.state == StateConnected {
		connAt = m.connectedAt.Unix()
	}
	activeName := m.cfg.Host
	if node := m.cfg.ActiveServer(); node != nil {
		activeName = node.Name
	}
	return Status{
		State:           m.state,
		LastError:       m.lastError,
		ConnectedAt:     connAt,
		ActiveConns:     m.activeConns.Load(),
		BytesUp:         m.bytesUp.Load(),
		BytesDown:       m.bytesDown.Load(),
		SocksAddr:       fmt.Sprintf("127.0.0.1:%d", m.cfg.LocalSocksPort),
		HTTPAddr:        fmt.Sprintf("127.0.0.1:%d", m.cfg.LocalHTTPPort),
		RoutingMode:     m.cfg.RoutingMode,
		ActiveName:      activeName,
		ActiveLatencyMs: m.activeLatencyMs,
		LastRuleName:    m.lastRuleName,
		Logs:            logsCopy,
		RecentConns:     connsCopy,
	}
}

func (m *Manager) Start() error {
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.state = StateConnecting
	m.lastError = ""
	cfg := m.cfg
	m.mu.Unlock()
	m.notifyState(StateConnecting)

	socksAddr := fmt.Sprintf("127.0.0.1:%d", cfg.LocalSocksPort)
	httpAddr := fmt.Sprintf("127.0.0.1:%d", cfg.LocalHTTPPort)

	socksLn, err := net.Listen("tcp", socksAddr)
	if err != nil {
		m.setError(fmt.Sprintf("监听本地 SOCKS5 端口 %s 失败: %v", socksAddr, err))
		cancel()
		m.mu.Lock()
		m.cancel = nil
		m.mu.Unlock()
		return err
	}
	httpLn, err := net.Listen("tcp", httpAddr)
	if err != nil {
		_ = socksLn.Close()
		m.setError(fmt.Sprintf("监听本地 HTTP 端口 %s 失败: %v", httpAddr, err))
		cancel()
		m.mu.Lock()
		m.cancel = nil
		m.mu.Unlock()
		return err
	}

	m.mu.Lock()
	m.socksLn = socksLn
	m.httpLn = httpLn
	m.autoLaunchedOnce = false
	enableSysProxy := cfg.SetSystemProxy
	if enableSysProxy {
		m.sysProxyOn = true
	}
	m.mu.Unlock()

	if enableSysProxy {
		_ = sysproxy.Enable(cfg.LocalHTTPPort, cfg.LocalSocksPort)
		m.log("info", "已自动接管系统代理: HTTP=%s, SOCKS5=%s", httpAddr, socksAddr)
	} else {
		m.log("info", "本地通道已就绪: HTTP=%s, SOCKS5=%s (未开启系统代理)", httpAddr, socksAddr)
	}

	go m.acceptSocks(ctx, socksLn)
	go m.acceptHTTP(ctx, httpLn)
	go m.maintainSSH(ctx)

	return nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	cancel := m.cancel
	m.cancel = nil
	socksLn := m.socksLn
	m.socksLn = nil
	httpLn := m.httpLn
	m.httpLn = nil
	client := m.client
	m.client = nil
	m.state = StateDisconnected
	m.connectedAt = time.Time{}
	m.activeLatencyMs = 0
	m.lastRuleName = ""
	disableSysProxy := m.sysProxyOn
	m.sysProxyOn = false
	m.mu.Unlock()

	if disableSysProxy {
		_ = sysproxy.Disable()
	}

	if cancel != nil {
		cancel()
	}
	if socksLn != nil {
		_ = socksLn.Close()
	}
	if httpLn != nil {
		_ = httpLn.Close()
	}
	if client != nil {
		_ = client.Close()
	}

	m.pinnedMu.Lock()
	for id, pc := range m.pinnedClients {
		_ = pc.Close()
		delete(m.pinnedClients, id)
	}
	m.pinnedMu.Unlock()

	m.notifyState(StateDisconnected)
	m.log("info", "链路已断开")
}

func (m *Manager) setError(msg string) {
	m.mu.Lock()
	m.state = StateError
	m.lastError = msg
	m.mu.Unlock()
	m.notifyState(StateError)
	m.log("error", "%s", msg)
}

func (m *Manager) getActiveClient() *ssh.Client {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.client
}

// getClientForServer returns the SSH client for a specific ServerID.
// If serverID is empty or matches the active server, returns the active client.
// Otherwise lazily connects and caches an SSH client for the pinned server.
func (m *Manager) getClientForServer(serverID string) (*ssh.Client, error) {
	cfg := m.GetConfig()
	if serverID == "" || serverID == cfg.ActiveServerID {
		c := m.getActiveClient()
		if c == nil {
			return nil, errors.New("主 SSH 隧道未连接")
		}
		return c, nil
	}

	node := cfg.FindServer(serverID)
	if node == nil {
		return nil, fmt.Errorf("未找到指定节点 (%s)", serverID)
	}

	m.pinnedMu.Lock()
	defer m.pinnedMu.Unlock()

	if existing, ok := m.pinnedClients[serverID]; ok && existing != nil {
		return existing, nil
	}

	m.log("info", "正在按规则建立指定节点连接: %s (%s:%d)...", node.Name, node.Host, node.Port)
	c, err := dialSSHNode(*node)
	if err != nil {
		m.log("error", "指定节点 %s 连接失败: %v", node.Name, err)
		return nil, err
	}
	m.pinnedClients[serverID] = c
	m.log("success", "指定节点 %s 已连接就绪", node.Name)

	// Keepalive + cleanup if this pinned connection drops
	go func(id string, cl *ssh.Client) {
		done := make(chan struct{})
		go func() {
			_ = cl.Wait()
			close(done)
		}()
		tk := time.NewTicker(20 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-done:
				m.invalidatePinnedClient(id, cl)
				return
			case <-tk.C:
				if _, _, err := cl.SendRequest("keepalive@openssh.com", true, nil); err != nil {
					_ = cl.Close()
					m.invalidatePinnedClient(id, cl)
					return
				}
			}
		}
	}(serverID, c)

	return c, nil
}

func (m *Manager) invalidatePinnedClient(serverID string, cl *ssh.Client) {
	m.pinnedMu.Lock()
	if m.pinnedClients[serverID] == cl {
		delete(m.pinnedClients, serverID)
	}
	m.pinnedMu.Unlock()
}

func (m *Manager) maintainSSH(ctx context.Context) {
	backoff := 2 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		cfg := m.GetConfig()
		node := cfg.ActiveServer()
		if node == nil {
			m.setError("尚未配置任何服务器节点")
			return
		}

		m.mu.Lock()
		if m.state != StateReconnecting {
			m.state = StateConnecting
		}
		st := m.state
		m.mu.Unlock()
		m.notifyState(st)

		m.log("info", "正在连接 [%s] %s@%s:%d ...", node.Name, node.Username, node.Host, node.Port)
		client, err := dialSSHNode(*node)
		if err != nil {
			m.mu.Lock()
			m.state = StateReconnecting
			m.lastError = err.Error()
			m.mu.Unlock()
			m.notifyState(StateReconnecting)
			m.log("error", "SSH 连接失败: %v（%v 后自动重连）", err, backoff)

			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 15*time.Second {
				backoff += 3 * time.Second
			}
			continue
		}

		backoff = 2 * time.Second
		lat := measureTCPLatency(node.Host, node.Port)
		m.mu.Lock()
		m.client = client
		m.state = StateConnected
		m.lastError = ""
		m.connectedAt = time.Now()
		m.activeLatencyMs = lat
		shouldAutoLaunch := !m.autoLaunchedOnce && !m.cfg.SetSystemProxy
		if shouldAutoLaunch {
			m.autoLaunchedOnce = true
		}
		appsToLaunch := append([]config.TargetApp(nil), m.cfg.TargetApps...)
		hp, sp := m.cfg.LocalHTTPPort, m.cfg.LocalSocksPort
		m.mu.Unlock()
		m.notifyState(StateConnected)
		m.log("success", "已连接到 [%s] %s:%d（延迟 %d ms）", node.Name, node.Host, node.Port, lat)

		if shouldAutoLaunch {
			for _, app := range appsToLaunch {
				if app.AutoLaunch {
					if err := applaunch.Launch(app, hp, sp); err != nil {
						m.log("warn", "自动注入启动「%s」失败: %v", app.Name, err)
					} else {
						m.log("info", "已通过专属链路自动启动「%s」", app.Name)
					}
				}
			}
		}

		doneCh := make(chan error, 1)
		go func() {
			doneCh <- client.Wait()
		}()

		ticker := time.NewTicker(15 * time.Second)
		keepaliveFailed := false

	loop:
		for {
			select {
			case <-ctx.Done():
				ticker.Stop()
				_ = client.Close()
				return
			case err := <-doneCh:
				ticker.Stop()
				m.log("warn", "SSH 连接中断: %v", err)
				break loop
			case <-m.reconnectCh:
				ticker.Stop()
				m.log("warn", "检测到网络切换/休眠断链，立即触发快速重连...")
				_ = client.Close()
				break loop
			case <-ticker.C:
				kaStart := time.Now()
				kaDone := make(chan error, 1)
				go func() {
					_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
					kaDone <- err
				}()
				select {
				case err := <-kaDone:
					if err != nil {
						keepaliveFailed = true
						m.log("warn", "SSH 心跳超时/失败: %v", err)
						_ = client.Close()
						break loop
					}
					rtt := time.Since(kaStart).Milliseconds()
					m.mu.Lock()
					m.activeLatencyMs = rtt
					m.mu.Unlock()
					m.notifyState(StateConnected)
				case <-time.After(10 * time.Second):
					keepaliveFailed = true
					m.log("warn", "SSH 心跳响应超时，正在重连...")
					_ = client.Close()
					break loop
				case <-ctx.Done():
					ticker.Stop()
					_ = client.Close()
					return
				}
			}
		}

		m.mu.Lock()
		if m.client == client {
			m.client = nil
		}
		if ctx.Err() == nil {
			m.state = StateReconnecting
			if keepaliveFailed {
				m.lastError = "网络波动导致心跳超时，正在自动重连"
			}
		}
		m.mu.Unlock()
		if ctx.Err() == nil {
			m.notifyState(StateReconnecting)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func dialSSHNode(node config.ServerNode) (*ssh.Client, error) {
	keyPath := config.ExpandPath(node.KeyPath)
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("无法读取私钥文件 (%s): %w", keyPath, err)
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("私钥格式无效: %w", err)
	}

	hostKeyCallback, err := tofuHostKeyCallback()
	if err != nil {
		return nil, err
	}

	sshCfg := &ssh.ClientConfig{
		User: node.Username,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: hostKeyCallback,
		Timeout:         12 * time.Second,
	}

	addr := net.JoinHostPort(strings.TrimSpace(node.Host), strconv.Itoa(node.Port))
	rawConn, err := net.DialTimeout("tcp", addr, 12*time.Second)
	if err != nil {
		return nil, err
	}
	if tcpConn, ok := rawConn.(*net.TCPConn); ok {
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(15 * time.Second)
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, sshCfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func tofuHostKeyCallback() (ssh.HostKeyCallback, error) {
	dir, err := config.Dir()
	if err != nil {
		return nil, err
	}
	knownPath := filepath.Join(dir, "known_hosts")

	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		keyLine := fmt.Sprintf("%s %s", hostname, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))))
		data, err := os.ReadFile(knownPath)
		if err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				parts := strings.SplitN(line, " ", 2)
				if len(parts) == 2 && parts[0] == hostname {
					if line == keyLine {
						return nil
					}
					return fmt.Errorf("服务器主机指纹变更 (%s)，如已重装服务器请删除 %s 后重试", hostname, knownPath)
				}
			}
		}
		f, err := os.OpenFile(knownPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err == nil {
			_, _ = f.WriteString(keyLine + "\n")
			_ = f.Close()
		}
		return nil
	}, nil
}

func (m *Manager) dialTarget(target string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		host = target
	}
	m.mu.RLock()
	eng := m.ruleEngine
	m.mu.RUnlock()

	res := eng.Match(host)
	m.recordConn(target, res.Action, res.RuleName, res.Rule)

	if res.Action == rules.ActionDirect {
		return net.DialTimeout("tcp", target, 10*time.Second)
	}

	client, err := m.getClientForServer(res.ServerID)
	if err != nil {
		return nil, err
	}
	conn, err := client.Dial("tcp", target)
	if err != nil {
		// ssh.OpenChannelError means the SSH tunnel is healthy and the remote target itself refused/failed.
		// Any other error indicates the underlying SSH transport died (e.g. sleep/wake or Wi-Fi switch).
		var openErr *ssh.OpenChannelError
		if !errors.As(err, &openErr) {
			if res.ServerID != "" {
				_ = client.Close()
				m.invalidatePinnedClient(res.ServerID, client)
				if fresh, retryErr := m.getClientForServer(res.ServerID); retryErr == nil {
					return fresh.Dial("tcp", target)
				}
			} else {
				select {
				case m.reconnectCh <- struct{}{}:
				default:
				}
			}
		}
	}
	return conn, err
}

func (m *Manager) relay(local, remote net.Conn) {
	m.activeConns.Add(1)
	defer m.activeConns.Add(-1)
	defer local.Close()
	defer remote.Close()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		n, _ := io.Copy(remote, local)
		m.bytesUp.Add(n)
		if cw, ok := remote.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		n, _ := io.Copy(local, remote)
		m.bytesDown.Add(n)
		if cw, ok := local.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	wg.Wait()
}

// --- SOCKS5 Server (127.0.0.1 only) ---

func (m *Manager) acceptSocks(ctx context.Context, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		go m.handleSocks(conn)
	}
}

func (m *Manager) handleSocks(conn net.Conn) {
	defer func() {
		if r := recover(); r != nil {
			_ = conn.Close()
		}
	}()

	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	buf := make([]byte, 260)
	if _, err := io.ReadFull(conn, buf[:2]); err != nil {
		_ = conn.Close()
		return
	}
	if buf[0] != 0x05 {
		_ = conn.Close()
		return
	}
	nMethods := int(buf[1])
	if _, err := io.ReadFull(conn, buf[:nMethods]); err != nil {
		_ = conn.Close()
		return
	}
	if _, err := conn.Write([]byte{0x05, 0x00}); err != nil {
		_ = conn.Close()
		return
	}

	if _, err := io.ReadFull(conn, buf[:4]); err != nil {
		_ = conn.Close()
		return
	}
	if buf[0] != 0x05 || buf[1] != 0x01 {
		_, _ = conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		_ = conn.Close()
		return
	}

	var host string
	switch buf[3] {
	case 0x01:
		if _, err := io.ReadFull(conn, buf[:4]); err != nil {
			_ = conn.Close()
			return
		}
		host = net.IP(buf[:4]).String()
	case 0x03:
		if _, err := io.ReadFull(conn, buf[:1]); err != nil {
			_ = conn.Close()
			return
		}
		dLen := int(buf[0])
		if _, err := io.ReadFull(conn, buf[:dLen]); err != nil {
			_ = conn.Close()
			return
		}
		host = string(buf[:dLen])
	case 0x04:
		if _, err := io.ReadFull(conn, buf[:16]); err != nil {
			_ = conn.Close()
			return
		}
		host = net.IP(buf[:16]).String()
	default:
		_, _ = conn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		_ = conn.Close()
		return
	}

	if _, err := io.ReadFull(conn, buf[:2]); err != nil {
		_ = conn.Close()
		return
	}
	port := binary.BigEndian.Uint16(buf[:2])
	target := net.JoinHostPort(host, strconv.Itoa(int(port)))

	remote, err := m.dialTarget(target)
	if err != nil {
		_, _ = conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		_ = conn.Close()
		return
	}

	_, err = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	if err != nil {
		_ = remote.Close()
		_ = conn.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})
	m.relay(conn, remote)
}

// --- HTTP / CONNECT Proxy Server (127.0.0.1 only) ---

func (m *Manager) acceptHTTP(ctx context.Context, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		go m.handleHTTP(conn)
	}
}

func (m *Manager) handleHTTP(conn net.Conn) {
	defer func() {
		if r := recover(); r != nil {
			_ = conn.Close()
		}
	}()

	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		_ = conn.Close()
		return
	}

	if req.Method == http.MethodConnect {
		target := req.Host
		if !strings.Contains(target, ":") {
			target += ":443"
		}
		remote, err := m.dialTarget(target)
		if err != nil {
			_, _ = conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
			_ = conn.Close()
			return
		}
		_, err = conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		if err != nil {
			_ = remote.Close()
			_ = conn.Close()
			return
		}
		if br.Buffered() > 0 {
			buffered := make([]byte, br.Buffered())
			if _, err := io.ReadFull(br, buffered); err == nil {
				_, _ = remote.Write(buffered)
			}
		}
		m.relay(conn, remote)
		return
	}

	target := req.Host
	if target == "" {
		target = req.URL.Host
	}
	if !strings.Contains(target, ":") {
		target += ":80"
	}
	remote, err := m.dialTarget(target)
	if err != nil {
		_, _ = conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		_ = conn.Close()
		return
	}
	req.RequestURI = ""
	req.Header.Del("Proxy-Connection")
	if err := req.Write(remote); err != nil {
		_ = remote.Close()
		_ = conn.Close()
		return
	}
	m.relay(conn, remote)
}

func measureTCPLatency(host string, port int) int64 {
	addr := net.JoinHostPort(strings.TrimSpace(host), strconv.Itoa(port))
	start := time.Now()
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return -1
	}
	_ = c.Close()
	return time.Since(start).Milliseconds()
}

func (m *Manager) PingServers() []ServerPing {
	cfg := m.GetConfig()
	results := make([]ServerPing, len(cfg.Servers))
	var wg sync.WaitGroup
	for i, s := range cfg.Servers {
		wg.Add(1)
		go func(idx int, node config.ServerNode) {
			defer wg.Done()
			addr := net.JoinHostPort(strings.TrimSpace(node.Host), strconv.Itoa(node.Port))
			start := time.Now()
			c, err := net.DialTimeout("tcp", addr, 4*time.Second)
			elapsed := time.Since(start).Milliseconds()
			if err != nil {
				results[idx] = ServerPing{ID: node.ID, OK: false, LatencyMs: -1, Error: "超时/不可达"}
				return
			}
			_ = c.Close()
			results[idx] = ServerPing{ID: node.ID, OK: true, LatencyMs: elapsed}
		}(i, s)
	}
	wg.Wait()
	return results
}

func (m *Manager) CheckEndpoints() []EndpointResult {
	m.mu.RLock()
	targets := m.ruleEngine.TestTargets()
	m.mu.RUnlock()

	results := make([]EndpointResult, len(targets))
	var wg sync.WaitGroup
	for i, ep := range targets {
		wg.Add(1)
		go func(idx int, t rules.TestTarget) {
			defer wg.Done()
			cl, err := m.getClientForServer(t.ServerID)
			if err != nil {
				results[idx] = EndpointResult{
					Name:  t.Name,
					URL:   t.URL,
					OK:    false,
					Error: err.Error(),
				}
				return
			}
			tr := &http.Transport{
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					return cl.Dial(network, addr)
				},
				TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
			}
			httpClient := &http.Client{Transport: tr, Timeout: 10 * time.Second}
			start := time.Now()
			req, _ := http.NewRequest(http.MethodHead, t.URL, nil)
			resp, err := httpClient.Do(req)
			elapsed := time.Since(start).Milliseconds()
			if err != nil {
				results[idx] = EndpointResult{
					Name:      t.Name,
					URL:       t.URL,
					OK:        false,
					LatencyMs: elapsed,
					Error:     err.Error(),
				}
				return
			}
			_ = resp.Body.Close()
			results[idx] = EndpointResult{
				Name:      t.Name,
				URL:       t.URL,
				OK:        resp.StatusCode > 0 && resp.StatusCode < 500,
				Status:    resp.StatusCode,
				LatencyMs: elapsed,
			}
		}(i, ep)
	}
	wg.Wait()
	return results
}
