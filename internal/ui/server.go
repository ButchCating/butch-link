package ui

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"antigravity-link/internal/applaunch"
	"antigravity-link/internal/bundle"
	"antigravity-link/internal/config"
	"antigravity-link/internal/deploy"
	"antigravity-link/internal/rules"
	"antigravity-link/internal/sysproxy"
	"antigravity-link/internal/tunnel"
	"antigravity-link/internal/version"
)

//go:embed index.html
var indexHTML []byte

//go:embed logo.png
var logoPNG []byte

type Server struct {
	mgr          *tunnel.Manager
	onOpenWindow func()
	onQuit       func()
}

func NewServer(mgr *tunnel.Manager, onOpenWindow, onQuit func()) *Server {
	return &Server{mgr: mgr, onOpenWindow: onOpenWindow, onQuit: onQuit}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("/logo.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		_, _ = w.Write(logoPNG)
	})
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/key", s.handleKey)
	mux.HandleFunc("/api/connect", s.handleConnect)
	mux.HandleFunc("/api/disconnect", s.handleDisconnect)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/servers/select", s.handleSelectServer)
	mux.HandleFunc("/api/servers/add", s.handleAddServer)
	mux.HandleFunc("/api/servers/update", s.handleUpdateServer)
	mux.HandleFunc("/api/servers/delete", s.handleDeleteServer)
	mux.HandleFunc("/api/servers/ping", s.handlePingServers)
	mux.HandleFunc("/api/apps/scan", s.handleScanApps)
	mux.HandleFunc("/api/apps/add", s.handleAddApp)
	mux.HandleFunc("/api/apps/delete", s.handleDeleteApp)
	mux.HandleFunc("/api/apps/toggle-auto", s.handleToggleAppAuto)
	mux.HandleFunc("/api/apps/launch", s.handleLaunchApp)
	mux.HandleFunc("/api/apps/launch-all", s.handleLaunchAllApps)
	mux.HandleFunc("/api/deploy", s.handleDeploy)
	mux.HandleFunc("/api/export", s.handleExport)
	mux.HandleFunc("/api/import", s.handleImport)
	mux.HandleFunc("/api/check", s.handleCheck)
	mux.HandleFunc("/api/update/check", s.handleCheckUpdate)
	mux.HandleFunc("/api/sysproxy/clean", s.handleCleanProxyCache)
	mux.HandleFunc("/api/show", s.handleShow)
	mux.HandleFunc("/api/quit", s.handleQuit)
	return localOriginGuard(mux)
}

// localOriginGuard prevents CSRF and DNS-rebinding attacks from external browser tabs.
func localOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(strings.TrimSpace(r.Host))
		if host != "127.0.0.1:18088" && host != "localhost:18088" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden host"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
			if origin != "" && origin != "http://127.0.0.1:18088" && origin != "http://localhost:18088" {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden origin"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleKey(w http.ResponseWriter, r *http.Request) {
	privPath, pubLine, err := config.EnsureButchKey()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"key_path":       privPath,
		"public_key":     pubLine,
		"deploy_command": config.ManualDeployCommand(pubLine),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	cfg := s.mgr.GetConfig()
	keyExists := false
	if node := cfg.ActiveServer(); node != nil {
		_, err := os.Stat(config.ExpandPath(node.KeyPath))
		keyExists = err == nil
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     s.mgr.Status(),
		"config":     cfg,
		"presets":    rules.AllPresets,
		"key_exists": keyExists,
		"os":         runtime.GOOS,
		"arch":       runtime.GOARCH,
		"mobile":     runtime.GOOS == "android" || runtime.GOOS == "ios",
		"version":    version.Current,
	})
}

func (s *Server) handleCheckUpdate(w http.ResponseWriter, r *http.Request) {
	proxyAddr := ""
	st := s.mgr.Status()
	if st.State == tunnel.StateConnected && st.HTTPAddr != "" {
		proxyAddr = "http://" + st.HTTPAddr
	}
	info, err := version.CheckLatest(proxyAddr)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":           err.Error(),
			"current_version": version.Current,
			"release_url":     version.ReleasesURL,
		})
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handlePingServers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"results": s.mgr.PingServers(),
	})
}

func (s *Server) handleScanApps(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"apps": applaunch.ScanInstalledApps(),
	})
}

func (s *Server) handleAddApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	cfg := s.mgr.GetConfig()
	var req struct {
		Name       string `json:"name"`
		Path       string `json:"path"`
		AutoLaunch bool   `json:"auto_launch"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数解析失败"})
		return
	}
	name := strings.TrimSpace(req.Name)
	path := strings.TrimSpace(req.Path)
	if name == "" || path == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写应用名称和程序路径"})
		return
	}
	app := config.TargetApp{
		ID:         config.NewServerID(),
		Name:       name,
		Path:       path,
		AutoLaunch: req.AutoLaunch,
	}
	cfg.TargetApps = append(cfg.TargetApps, app)
	if err := config.Save(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存失败: " + err.Error()})
		return
	}
	s.mgr.UpdateConfig(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mgr.GetConfig()})
}

func (s *Server) handleDeleteApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请指定应用 ID"})
		return
	}
	cfg := s.mgr.GetConfig()
	kept := make([]config.TargetApp, 0, len(cfg.TargetApps))
	for _, a := range cfg.TargetApps {
		if a.ID != req.ID {
			kept = append(kept, a)
		}
	}
	cfg.TargetApps = kept
	_ = config.Save(cfg)
	s.mgr.UpdateConfig(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mgr.GetConfig()})
}

func (s *Server) handleToggleAppAuto(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	cfg := s.mgr.GetConfig()
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请指定应用 ID"})
		return
	}
	for i := range cfg.TargetApps {
		if cfg.TargetApps[i].ID == req.ID {
			cfg.TargetApps[i].AutoLaunch = !cfg.TargetApps[i].AutoLaunch
			break
		}
	}
	_ = config.Save(cfg)
	s.mgr.UpdateConfig(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mgr.GetConfig()})
}

func (s *Server) handleLaunchApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	cfg := s.mgr.GetConfig()
	st := s.mgr.Status()
	if st.State != tunnel.StateConnected {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先点击「连接链路」，再注入启动指定应用"})
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请指定应用 ID"})
		return
	}
	for _, app := range cfg.TargetApps {
		if app.ID == req.ID {
			if err := applaunch.Launch(app, cfg.LocalHTTPPort, cfg.LocalSocksPort); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "未找到该应用"})
}

func (s *Server) handleLaunchAllApps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	cfg := s.mgr.GetConfig()
	st := s.mgr.Status()
	if st.State != tunnel.StateConnected {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先点击「连接链路」，再注入启动应用"})
		return
	}
	if len(cfg.TargetApps) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未添加任何指定应用"})
		return
	}
	launched := 0
	var errs []string
	for _, app := range cfg.TargetApps {
		if err := applaunch.Launch(app, cfg.LocalHTTPPort, cfg.LocalSocksPort); err != nil {
			errs = append(errs, err.Error())
		} else {
			launched++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       launched > 0,
		"launched": launched,
		"total":    len(cfg.TargetApps),
		"errors":   errs,
	})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	if err := s.mgr.Start(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	s.mgr.Stop()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSelectServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请指定节点 ID"})
		return
	}
	if err := s.mgr.SwitchServer(req.ID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mgr.GetConfig()})
}

func (s *Server) handleAddServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		Name     string `json:"name"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
		KeyPath  string `json:"key_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数解析失败"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写服务器节点名称"})
		return
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写服务器 IP 或域名"})
		return
	}
	port := req.Port
	if port <= 0 {
		port = 22
	}
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = "root"
	}

	keyPath := strings.TrimSpace(req.KeyPath)
	if keyPath == "" {
		butchKey, _, err := config.EnsureButchKey()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		keyPath = butchKey
	}

	cfg := s.mgr.GetConfig()
	node := config.ServerNode{
		ID:       config.NewServerID(),
		Name:     name,
		Host:     host,
		Port:     port,
		Username: user,
		KeyPath:  keyPath,
	}
	cfg.Servers = append(cfg.Servers, node)
	if cfg.ActiveServerID == "" {
		cfg.ActiveServerID = node.ID
	}
	if err := config.Save(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存配置失败: " + err.Error()})
		return
	}
	s.mgr.UpdateConfig(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": node, "config": s.mgr.GetConfig()})
}

func (s *Server) handleUpdateServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数解析失败"})
		return
	}
	name := strings.TrimSpace(req.Name)
	host := strings.TrimSpace(req.Host)
	if name == "" || host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写服务器名称和 IP/域名"})
		return
	}
	port := req.Port
	if port <= 0 {
		port = 22
	}
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = "root"
	}

	cfg := s.mgr.GetConfig()
	found := false
	connChanged := false
	for i := range cfg.Servers {
		if cfg.Servers[i].ID == req.ID {
			if cfg.ActiveServerID == req.ID && (cfg.Servers[i].Host != host || cfg.Servers[i].Port != port || cfg.Servers[i].Username != user) {
				connChanged = true
			}
			cfg.Servers[i].Name = name
			cfg.Servers[i].Host = host
			cfg.Servers[i].Port = port
			cfg.Servers[i].Username = user
			found = true
			break
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "未找到该服务器节点"})
		return
	}
	cfg.Normalize()
	if err := config.Save(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存失败: " + err.Error()})
		return
	}
	s.mgr.UpdateConfig(cfg)
	if connChanged && s.mgr.Status().State != tunnel.StateDisconnected {
		s.mgr.Stop()
		_ = s.mgr.Start()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mgr.GetConfig()})
}

func (s *Server) handleDeleteServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请指定节点 ID"})
		return
	}
	cfg := s.mgr.GetConfig()
	filtered := make([]config.ServerNode, 0, len(cfg.Servers))
	for _, n := range cfg.Servers {
		if n.ID != req.ID {
			filtered = append(filtered, n)
		}
	}
	cfg.Servers = filtered
	keptRules := make([]config.NamedRule, 0, len(cfg.NamedRules))
	for _, nr := range cfg.NamedRules {
		if nr.ServerID != req.ID {
			keptRules = append(keptRules, nr)
		}
	}
	cfg.NamedRules = keptRules
	if cfg.ActiveServerID == req.ID {
		if len(cfg.Servers) > 0 {
			cfg.ActiveServerID = cfg.Servers[0].ID
		} else {
			cfg.ActiveServerID = ""
		}
	}
	cfg.Normalize()
	if err := config.Save(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存失败: " + err.Error()})
		return
	}
	if len(cfg.Servers) == 0 {
		s.mgr.Stop()
	}
	s.mgr.UpdateConfig(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mgr.GetConfig()})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, s.mgr.GetConfig())
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var cfg config.Config
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数解析失败: " + err.Error()})
		return
	}
	cfg.Normalize()
	if err := config.Save(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存配置失败: " + err.Error()})
		return
	}
	s.mgr.UpdateConfig(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mgr.GetConfig()})
}

func (s *Server) handleDeploy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		Name     string `json:"name"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数解析失败"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写服务器节点名称"})
		return
	}
	res := deploy.AutoDeploy(deploy.Request{
		Host:     req.Host,
		Port:     req.Port,
		Username: req.Username,
		Password: req.Password,
	})
	if !res.OK {
		writeJSON(w, http.StatusBadRequest, res)
		return
	}

	cfg := s.mgr.GetConfig()
	host := strings.TrimSpace(req.Host)
	port := req.Port
	if port <= 0 {
		port = 22
	}
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = "root"
	}

	targetID := ""
	for i := range cfg.Servers {
		if cfg.Servers[i].Host == host && cfg.Servers[i].Port == port && cfg.Servers[i].Username == user {
			cfg.Servers[i].Name = name
			cfg.Servers[i].KeyPath = res.KeyPath
			targetID = cfg.Servers[i].ID
			break
		}
	}
	if targetID == "" {
		node := config.ServerNode{
			ID:       config.NewServerID(),
			Name:     name,
			Host:     host,
			Port:     port,
			Username: user,
			KeyPath:  res.KeyPath,
		}
		cfg.Servers = append(cfg.Servers, node)
		targetID = node.ID
	}
	if cfg.ActiveServerID == "" {
		cfg.ActiveServerID = targetID
	}
	_ = config.Save(cfg)
	s.mgr.UpdateConfig(cfg)

	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数解析失败"})
		return
	}
	data, err := bundle.ExportFromConfig(s.mgr.GetConfig(), req.Password)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"filename": "butch-link-backup.butch",
		"content":  string(data),
	})
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		Content  string `json:"content"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数解析失败"})
		return
	}
	payload, err := bundle.Decrypt([]byte(req.Content), req.Password)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	butchKeyPath, _, _ := config.EnsureButchKey()
	if strings.TrimSpace(payload.ButchPrivateKey) != "" {
		if installed, err := config.InstallButchPrivateKey(payload.ButchPrivateKey); err == nil {
			butchKeyPath = installed
		}
	}

	cfg := s.mgr.GetConfig()
	added := 0
	for _, srv := range payload.Servers {
		srv.KeyPath = butchKeyPath
		if srv.Port <= 0 {
			srv.Port = 22
		}
		if strings.TrimSpace(srv.Username) == "" {
			srv.Username = "root"
		}
		exists := false
		for i := range cfg.Servers {
			if cfg.Servers[i].Host == srv.Host && cfg.Servers[i].Port == srv.Port && cfg.Servers[i].Username == srv.Username {
				cfg.Servers[i].Name = srv.Name
				cfg.Servers[i].KeyPath = butchKeyPath
				exists = true
				break
			}
		}
		if !exists {
			if srv.ID == "" {
				srv.ID = config.NewServerID()
			}
			cfg.Servers = append(cfg.Servers, srv)
			added++
		}
	}
	if len(payload.HostRoutes) > 0 {
		cfg.HostRoutes = payload.HostRoutes
	}
	if len(payload.EnabledPresets) > 0 {
		cfg.EnabledPresets = payload.EnabledPresets
	}
	if len(payload.NamedRules) > 0 {
		cfg.NamedRules = payload.NamedRules
	}
	cfg.Normalize()
	if err := config.Save(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存导入配置失败: " + err.Error()})
		return
	}
	s.mgr.UpdateConfig(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"imported": len(payload.Servers),
		"added":    added,
		"config":   s.mgr.GetConfig(),
	})
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	results := s.mgr.CheckEndpoints()
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleCleanProxyCache(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	actions, err := sysproxy.CleanCache()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"actions": actions,
	})
}

func (s *Server) handleShow(w http.ResponseWriter, r *http.Request) {
	if s.onOpenWindow != nil {
		s.onOpenWindow()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleQuit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	go func() {
		time.Sleep(200 * time.Millisecond)
		if s.onQuit != nil {
			s.onQuit()
		}
	}()
}
