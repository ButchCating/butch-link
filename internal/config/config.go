package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type ServerNode struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	KeyPath  string `json:"key_path"`
}

type NamedRule struct {
	Name     string `json:"name"`
	Match    string `json:"match"`               // "DOMAIN-SUFFIX" | "WILDCARD" | "DOMAIN" | "DOMAIN-KEYWORD" | "IP-CIDR"
	Pattern  string `json:"pattern"`             // e.g. "*.vercel.com"
	Action   string `json:"action"`              // "PROXY" | "DIRECT"
	ServerID string `json:"server_id,omitempty"` // optional: pin to a specific server ID
	Disabled bool   `json:"disabled,omitempty"`
}

type HostRoute struct {
	Name     string `json:"name"`
	Pattern  string `json:"pattern"`
	Match    string `json:"match"`
	ServerID string `json:"server_id"`
}

type TargetApp struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	AutoLaunch bool   `json:"auto_launch"`
}

type Config struct {
	// Legacy single-server fields kept synced with active server for backward compatibility
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
	KeyPath  string `json:"key_path,omitempty"`

	Servers        []ServerNode `json:"servers"`
	ActiveServerID string       `json:"active_server_id"`
	HostRoutes     []HostRoute  `json:"host_routes,omitempty"`
	TargetApps     []TargetApp  `json:"target_apps"`

	LocalSocksPort  int         `json:"local_socks_port"`
	LocalHTTPPort   int         `json:"local_http_port"`
	AutoConnect     bool        `json:"auto_connect"`
	SetSystemProxy  bool        `json:"set_system_proxy"`
	ProxyModeChosen bool        `json:"proxy_mode_chosen"`
	RoutingMode     string      `json:"routing_mode"`    // "rule" | "global"
	EnabledPresets  []string    `json:"enabled_presets"` // e.g. ["antigravity", "cn_direct"]
	NamedRules      []NamedRule `json:"named_rules"`
	CustomRules     []string    `json:"custom_rules,omitempty"` // legacy string rules (auto-migrated)
}

var (
	migrateOnce sync.Once
	customDirMu sync.RWMutex
	customDir   string
)

// SetCustomDir overrides the default ~/.butch-link storage directory (used on Android/iOS).
func SetCustomDir(dir string) {
	customDirMu.Lock()
	customDir = strings.TrimSpace(dir)
	customDirMu.Unlock()
}

func Dir() (string, error) {
	customDirMu.RLock()
	override := customDir
	customDirMu.RUnlock()
	if override != "" {
		if err := os.MkdirAll(override, 0700); err != nil {
			return "", err
		}
		return override, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".butch-link")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	migrateOnce.Do(func() {
		migrateLegacyDir(filepath.Join(home, ".antigravity-link"), dir)
	})
	return dir, nil
}

// migrateLegacyDir losslessly copies ~/.antigravity-link files to ~/.butch-link once.
func migrateLegacyDir(oldDir, newDir string) {
	if _, err := os.Stat(filepath.Join(newDir, "config.json")); err == nil {
		return // already migrated
	}
	if _, err := os.Stat(oldDir); err != nil {
		return // no legacy dir
	}
	for _, name := range []string{"butch_ed25519", "butch_ed25519.pub", "known_hosts"} {
		src := filepath.Join(oldDir, name)
		dst := filepath.Join(newDir, name)
		if data, err := os.ReadFile(src); err == nil {
			perm := os.FileMode(0600)
			if strings.HasSuffix(name, ".pub") {
				perm = 0644
			}
			_ = os.WriteFile(dst, data, perm)
		}
	}
	if data, err := os.ReadFile(filepath.Join(oldDir, "config.json")); err == nil {
		updated := strings.ReplaceAll(string(data), oldDir, newDir)
		_ = os.WriteFile(filepath.Join(newDir, "config.json"), []byte(updated), 0600)
	}
}

func FilePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func DefaultKeyPath() string {
	dir, err := Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "butch_ed25519")
}

func NewServerID() string {
	return fmt.Sprintf("srv-%d", time.Now().UnixNano())
}

// Default returns a clean, empty-server configuration suitable for any new machine or open-source release.
func Default() Config {
	return Config{
		Servers:         []ServerNode{},
		ActiveServerID:  "",
		HostRoutes:      []HostRoute{},
		TargetApps:      []TargetApp{},
		LocalSocksPort:  10808,
		LocalHTTPPort:   10809,
		AutoConnect:     false,
		SetSystemProxy:  true,
		ProxyModeChosen: false,
		RoutingMode:     "rule",
		EnabledPresets:  []string{"antigravity", "cn_direct"},
		NamedRules:      []NamedRule{},
	}
}

func (c *Config) Normalize() {
	if c.LocalSocksPort <= 0 {
		c.LocalSocksPort = 10808
	}
	if c.LocalHTTPPort <= 0 {
		c.LocalHTTPPort = 10809
	}
	if c.RoutingMode != "rule" && c.RoutingMode != "global" {
		c.RoutingMode = "rule"
	}
	if c.Servers == nil {
		c.Servers = []ServerNode{}
	}
	if c.NamedRules == nil {
		c.NamedRules = []NamedRule{}
	}
	if c.HostRoutes == nil {
		c.HostRoutes = []HostRoute{}
	}
	if c.TargetApps == nil {
		c.TargetApps = []TargetApp{}
	}

	// Migrate legacy string CustomRules into NamedRules
	if len(c.CustomRules) > 0 {
		for _, raw := range c.CustomRules {
			line := strings.TrimSpace(raw)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.Split(line, ",")
			var nr NamedRule
			if len(parts) == 1 {
				nr = NamedRule{Name: parts[0], Match: "DOMAIN-SUFFIX", Pattern: parts[0], Action: "PROXY"}
			} else {
				m := strings.ToUpper(strings.TrimSpace(parts[0]))
				p := strings.TrimSpace(parts[1])
				a := "PROXY"
				if len(parts) >= 3 && strings.ToUpper(strings.TrimSpace(parts[2])) == "DIRECT" {
					a = "DIRECT"
				}
				nr = NamedRule{Name: p, Match: m, Pattern: p, Action: a}
			}
			c.NamedRules = append(c.NamedRules, nr)
		}
		c.CustomRules = nil
	}

	// Migrate legacy HostRoutes into unified NamedRules with ServerID
	if len(c.HostRoutes) > 0 {
		for _, hr := range c.HostRoutes {
			if strings.TrimSpace(hr.Pattern) == "" || hr.ServerID == "" {
				continue
			}
			c.NamedRules = append([]NamedRule{{
				Name:     hr.Name,
				Match:    hr.Match,
				Pattern:  hr.Pattern,
				Action:   "PROXY",
				ServerID: hr.ServerID,
			}}, c.NamedRules...)
		}
		c.HostRoutes = []HostRoute{}
	}

	for i := range c.NamedRules {
		if strings.TrimSpace(c.NamedRules[i].Name) == "" {
			c.NamedRules[i].Name = c.NamedRules[i].Pattern
		}
		if strings.ContainsAny(c.NamedRules[i].Pattern, "*?") {
			c.NamedRules[i].Match = "WILDCARD"
		} else if c.NamedRules[i].Match == "" {
			c.NamedRules[i].Match = "DOMAIN-SUFFIX"
		}
		if strings.ToUpper(c.NamedRules[i].Action) != "DIRECT" || c.NamedRules[i].ServerID != "" {
			c.NamedRules[i].Action = "PROXY"
		} else {
			c.NamedRules[i].Action = "DIRECT"
		}
	}

	// Migrate legacy single-server config only if Servers is empty AND legacy Host is set
	if len(c.Servers) == 0 && strings.TrimSpace(c.Host) != "" {
		port := c.Port
		if port <= 0 {
			port = 22
		}
		user := strings.TrimSpace(c.Username)
		if user == "" {
			user = "root"
		}
		kp := strings.TrimSpace(c.KeyPath)
		if kp == "" {
			kp = DefaultKeyPath()
		}
		c.Servers = []ServerNode{{
			ID:       "srv-default",
			Name:     "默认节点",
			Host:     strings.TrimSpace(c.Host),
			Port:     port,
			Username: user,
			KeyPath:  kp,
		}}
		c.ActiveServerID = "srv-default"
	}

	for i := range c.Servers {
		if strings.TrimSpace(c.Servers[i].ID) == "" {
			c.Servers[i].ID = fmt.Sprintf("srv-%d", i+1)
		}
		if strings.TrimSpace(c.Servers[i].Name) == "" {
			c.Servers[i].Name = c.Servers[i].Host
		}
		if c.Servers[i].Port <= 0 {
			c.Servers[i].Port = 22
		}
		if strings.TrimSpace(c.Servers[i].Username) == "" {
			c.Servers[i].Username = "root"
		}
	}

	active := c.ActiveServer()
	if active == nil && len(c.Servers) > 0 {
		c.ActiveServerID = c.Servers[0].ID
		active = &c.Servers[0]
	}
	if active != nil {
		c.Host = active.Host
		c.Port = active.Port
		c.Username = active.Username
		c.KeyPath = active.KeyPath
	} else {
		c.ActiveServerID = ""
		c.Host = ""
		c.Port = 0
		c.Username = ""
		c.KeyPath = ""
	}
}

func (c *Config) ActiveServer() *ServerNode {
	for i := range c.Servers {
		if c.Servers[i].ID == c.ActiveServerID {
			return &c.Servers[i]
		}
	}
	return nil
}

func (c *Config) FindServer(id string) *ServerNode {
	for i := range c.Servers {
		if c.Servers[i].ID == id {
			return &c.Servers[i]
		}
	}
	return nil
}

func Load() Config {
	cfg := Default()
	path, err := FilePath()
	if err != nil {
		return cfg
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(data, &raw)
	_ = json.Unmarshal(data, &cfg)

	if _, hasPresets := raw["enabled_presets"]; !hasPresets {
		cfg.EnabledPresets = []string{"antigravity", "cn_direct"}
	}
	if _, hasSysProxy := raw["set_system_proxy"]; !hasSysProxy {
		cfg.SetSystemProxy = true
	}
	if _, hasServers := raw["servers"]; !hasServers {
		cfg.Servers = nil
	}
	cfg.Normalize()
	return cfg
}

func Save(cfg Config) error {
	cfg.Normalize()
	path, err := FilePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func ExpandPath(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "~/") || p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
