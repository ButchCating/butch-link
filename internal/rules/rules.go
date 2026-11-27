package rules

import (
	"net"
	"strings"

	"antigravity-link/internal/config"
)

type Action string

const (
	ActionProxy  Action = "PROXY"
	ActionDirect Action = "DIRECT"
)

type TestTarget struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	ServerID string `json:"server_id,omitempty"` // empty = active default server
}

type Preset struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Action      Action       `json:"action"`
	Domains     []string     `json:"domains"`
	TestTargets []TestTarget `json:"test_targets"`
}

var AllPresets = []Preset{
	{
		ID:          "antigravity",
		Name:        "Google AI / Antigravity",
		Description: "Google AI、Gemini API、Antigravity 及 Google 登录服务",
		Action:      ActionProxy,
		Domains: []string{
			"antigravity.google",
			"googleapis.com",
			"google.com",
			"gstatic.com",
			"googleusercontent.com",
			"gvt1.com",
			"gvt2.com",
			"googlesource.com",
			"pkg.dev",
		},
		TestTargets: []TestTarget{
			{Name: "Google AI", URL: "https://antigravity.google"},
			{Name: "Gemini API", URL: "https://generativelanguage.googleapis.com"},
		},
	},
	{
		ID:          "github",
		Name:        "GitHub",
		Description: "代码仓库、Raw 文件与 Releases 下载",
		Action:      ActionProxy,
		Domains: []string{
			"github.com",
			"githubusercontent.com",
			"githubassets.com",
			"github.io",
		},
		TestTargets: []TestTarget{
			{Name: "GitHub", URL: "https://github.com"},
		},
	},
	{
		ID:          "openai",
		Name:        "OpenAI / ChatGPT",
		Description: "OpenAI API 与 ChatGPT 网页端",
		Action:      ActionProxy,
		Domains: []string{
			"openai.com",
			"chatgpt.com",
			"oaistatic.com",
			"oaiusercontent.com",
		},
		TestTargets: []TestTarget{
			{Name: "OpenAI API", URL: "https://api.openai.com"},
		},
	},
	{
		ID:          "claude",
		Name:        "Claude (Anthropic)",
		Description: "Anthropic API 与 Claude 网页端",
		Action:      ActionProxy,
		Domains: []string{
			"anthropic.com",
			"claude.ai",
		},
		TestTargets: []TestTarget{
			{Name: "Claude", URL: "https://claude.ai"},
		},
	},
	{
		ID:          "devtools",
		Name:        "AI 与开发平台",
		Description: "HuggingFace、Cursor、Docker Hub、npm、PyPI",
		Action:      ActionProxy,
		Domains: []string{
			"huggingface.co",
			"cursor.sh",
			"cursor.com",
			"docker.io",
			"npmjs.org",
			"pypi.org",
		},
		TestTargets: []TestTarget{
			{Name: "HuggingFace", URL: "https://huggingface.co"},
		},
	},
	{
		ID:          "cn_direct",
		Name:        "国内网站直连 (.cn)",
		Description: "所有 .cn 域名强制本机直连，不消耗服务器流量",
		Action:      ActionDirect,
		Domains:     []string{"cn"},
	},
}

type Rule struct {
	Name     string
	Type     string // DOMAIN, DOMAIN-SUFFIX, DOMAIN-KEYWORD, WILDCARD, IP-CIDR
	Pattern  string
	Action   Action
	ServerID string // optional pinned server ID
	CIDR     *net.IPNet
	Raw      string
}

type MatchResult struct {
	Action   Action
	ServerID string // empty means active default server
	RuleName string // clean human-readable rule name
	Rule     string // detailed rule description
}

type Engine struct {
	mode        string
	hostRoutes  []Rule
	customRules []Rule
	presetRules []Rule
	testTargets []TestTarget
}

func NewEngine(cfg config.Config) *Engine {
	cfg.Normalize()
	mode := cfg.RoutingMode
	if mode != "global" {
		mode = "rule"
	}
	e := &Engine{mode: mode}

	serverNames := make(map[string]string, len(cfg.Servers))
	for _, s := range cfg.Servers {
		serverNames[s.ID] = s.Name
	}

	seenURL := make(map[string]bool)

	// 1. Pinned host-to-server routes (highest priority)
	for _, hr := range cfg.HostRoutes {
		pat := strings.ToLower(strings.TrimSpace(hr.Pattern))
		if pat == "" || hr.ServerID == "" {
			continue
		}
		mType := strings.ToUpper(strings.TrimSpace(hr.Match))
		if strings.ContainsAny(pat, "*?") {
			mType = "WILDCARD"
		} else if mType != "DOMAIN" && mType != "DOMAIN-KEYWORD" && mType != "WILDCARD" {
			mType = "DOMAIN-SUFFIX"
		}
		sName := serverNames[hr.ServerID]
		if sName == "" {
			sName = hr.ServerID
		}
		rName := strings.TrimSpace(hr.Name)
		if rName == "" {
			rName = pat
		}
		e.hostRoutes = append(e.hostRoutes, Rule{
			Name:     rName,
			Type:     mType,
			Pattern:  pat,
			Action:   ActionProxy,
			ServerID: hr.ServerID,
			Raw:      rName + " → " + sName,
		})
		if testHost := extractTestableHost(mType, pat); testHost != "" {
			u := "https://" + testHost
			if !seenURL[u] {
				seenURL[u] = true
				e.testTargets = append(e.testTargets, TestTarget{
					Name:     rName + " (" + sName + ")",
					URL:      u,
					ServerID: hr.ServerID,
				})
			}
		}
	}

	// 2. Preset service groups
	enabledSet := make(map[string]bool, len(cfg.EnabledPresets))
	for _, id := range cfg.EnabledPresets {
		enabledSet[id] = true
	}

	for _, p := range AllPresets {
		if !enabledSet[p.ID] {
			continue
		}
		for _, d := range p.Domains {
			e.presetRules = append(e.presetRules, Rule{
				Name:    p.Name,
				Type:    "DOMAIN-SUFFIX",
				Pattern: d,
				Action:  p.Action,
				Raw:     p.Name + " (" + d + ")",
			})
		}
		if p.Action == ActionProxy {
			for _, t := range p.TestTargets {
				if !seenURL[t.URL] {
					seenURL[t.URL] = true
					e.testTargets = append(e.testTargets, t)
				}
			}
		}
	}

	// 3. Named custom rules (pinned ServerID rules go into highest-priority hostRoutes)
	customTargetsAdded := 0
	for _, nr := range cfg.NamedRules {
		if nr.Disabled {
			continue
		}
		pat := strings.ToLower(strings.TrimSpace(nr.Pattern))
		if pat == "" {
			continue
		}
		mType := strings.ToUpper(strings.TrimSpace(nr.Match))
		if strings.ContainsAny(pat, "*?") {
			mType = "WILDCARD"
		} else if mType == "" {
			mType = "DOMAIN-SUFFIX"
		}
		action := ActionProxy
		if strings.ToUpper(nr.Action) == "DIRECT" && nr.ServerID == "" {
			action = ActionDirect
		}
		rName := strings.TrimSpace(nr.Name)
		if rName == "" {
			rName = pat
		}
		rawLabel := rName + " (" + pat + ")"
		if nr.ServerID != "" {
			sName := serverNames[nr.ServerID]
			if sName == "" {
				sName = nr.ServerID
			}
			rawLabel = rName + " → " + sName
		}
		r := Rule{
			Name:     rName,
			Type:     mType,
			Pattern:  pat,
			Action:   action,
			ServerID: nr.ServerID,
			Raw:      rawLabel,
		}
		if mType == "IP-CIDR" {
			_, ipnet, err := net.ParseCIDR(pat)
			if err != nil {
				continue
			}
			r.CIDR = ipnet
		}
		// Keep all NamedRules in strict top-to-bottom order so earlier rules
		// (including DIRECT exceptions) always take priority over later broad wildcards.
		e.customRules = append(e.customRules, r)

		if action == ActionProxy && customTargetsAdded < 6 {
			if testHost := extractTestableHost(mType, pat); testHost != "" {
				u := "https://" + testHost
				if !seenURL[u] {
					seenURL[u] = true
					tName := rName
					if nr.ServerID != "" {
						if sName := serverNames[nr.ServerID]; sName != "" {
							tName = rName + " (" + sName + ")"
						}
					}
					e.testTargets = append(e.testTargets, TestTarget{
						Name:     tName,
						URL:      u,
						ServerID: nr.ServerID,
					})
					customTargetsAdded++
				}
			}
		}
	}

	if len(e.testTargets) == 0 {
		e.testTargets = []TestTarget{
			{Name: "Google", URL: "https://www.google.com"},
		}
	}

	return e
}

func (e *Engine) TestTargets() []TestTarget {
	out := make([]TestTarget, len(e.testTargets))
	copy(out, e.testTargets)
	return out
}

func extractTestableHost(rType, pattern string) string {
	p := strings.TrimSpace(pattern)
	if strings.HasPrefix(p, "*.") {
		p = strings.TrimPrefix(p, "*.")
	} else if strings.HasPrefix(p, ".") {
		p = strings.TrimPrefix(p, ".")
	}
	if p == "" || strings.ContainsAny(p, "*?/") || !strings.Contains(p, ".") {
		return ""
	}
	if rType == "DOMAIN" || rType == "DOMAIN-SUFFIX" || rType == "WILDCARD" {
		return p
	}
	return ""
}

func isLocalOrPrivate(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || strings.HasSuffix(h, ".local") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func (e *Engine) Match(host string) MatchResult {
	h := strings.ToLower(strings.TrimSpace(host))
	if isLocalOrPrivate(h) {
		return MatchResult{Action: ActionDirect, RuleName: "本地/局域网", Rule: "LOCAL/LAN"}
	}

	// Global mode: 100% of non-local traffic routes directly through the active default server
	if e.mode == "global" {
		return MatchResult{Action: ActionProxy, RuleName: "全局模式", Rule: "GLOBAL"}
	}

	// 1. Legacy hostRoutes (if any)
	for _, r := range e.hostRoutes {
		if matchRule(r, h) {
			return MatchResult{Action: ActionProxy, ServerID: r.ServerID, RuleName: r.Name, Rule: r.Raw}
		}
	}

	// 2. Unified NamedRules (strict top-to-bottom order: DIRECT, default PROXY, or pinned ServerID)
	for _, r := range e.customRules {
		if matchRule(r, h) {
			return MatchResult{Action: r.Action, ServerID: r.ServerID, RuleName: r.Name, Rule: r.Raw}
		}
	}

	// 3. Preset DIRECT rules
	for _, r := range e.presetRules {
		if r.Action == ActionDirect && matchRule(r, h) {
			return MatchResult{Action: ActionDirect, RuleName: r.Name, Rule: r.Raw}
		}
	}

	// 4. Preset PROXY rules
	for _, r := range e.presetRules {
		if r.Action == ActionProxy && matchRule(r, h) {
			return MatchResult{Action: ActionProxy, RuleName: r.Name, Rule: r.Raw}
		}
	}

	return MatchResult{Action: ActionDirect, RuleName: "默认直连", Rule: "DEFAULT-DIRECT"}
}

func matchRule(r Rule, host string) bool {
	if strings.ContainsAny(r.Pattern, "*?") || r.Type == "WILDCARD" {
		return matchWildcard(r.Pattern, host)
	}
	switch r.Type {
	case "DOMAIN":
		return host == r.Pattern
	case "DOMAIN-SUFFIX":
		p := strings.TrimPrefix(r.Pattern, ".")
		return host == p || strings.HasSuffix(host, "."+p)
	case "DOMAIN-KEYWORD":
		return strings.Contains(host, r.Pattern)
	case "IP-CIDR":
		if r.CIDR == nil {
			return false
		}
		ip := net.ParseIP(host)
		return ip != nil && r.CIDR.Contains(ip)
	default:
		return false
	}
}

func matchWildcard(pattern, host string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	if p == "" {
		return false
	}
	if strings.HasPrefix(p, "*.") && !strings.ContainsAny(p[2:], "*?") {
		base := p[2:]
		return host == base || strings.HasSuffix(host, "."+base)
	}
	if strings.HasPrefix(p, ".") && !strings.ContainsAny(p[1:], "*?") {
		base := p[1:]
		return host == base || strings.HasSuffix(host, "."+base)
	}
	return globMatch(p, host)
}

func globMatch(pattern, s string) bool {
	px, sx := 0, 0
	starIdx, matchIdx := -1, 0
	for sx < len(s) {
		if px < len(pattern) && (pattern[px] == '?' || pattern[px] == s[sx]) {
			px++
			sx++
		} else if px < len(pattern) && pattern[px] == '*' {
			starIdx = px
			matchIdx = sx
			px++
		} else if starIdx != -1 {
			px = starIdx + 1
			matchIdx++
			sx = matchIdx
		} else {
			return false
		}
	}
	for px < len(pattern) && pattern[px] == '*' {
		px++
	}
	return px == len(pattern)
}
