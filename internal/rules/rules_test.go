package rules

import (
	"testing"

	"antigravity-link/internal/config"
)

func TestMultiServerPinningAndPresets(t *testing.T) {
	cfg := config.Config{
		RoutingMode: "rule",
		Servers: []config.ServerNode{
			{ID: "srv-kr", Name: "节点 A", Host: "203.0.113.10", Port: 22, Username: "root"},
			{ID: "srv-us", Name: "美国节点", Host: "1.2.3.4", Port: 22, Username: "root"},
		},
		ActiveServerID: "srv-kr",
		EnabledPresets: []string{"antigravity", "cn_direct"},
		HostRoutes: []config.HostRoute{
			{Name: "OpenAI 专用", Pattern: "openai.com", Match: "DOMAIN-SUFFIX", ServerID: "srv-us"},
		},
		NamedRules: []config.NamedRule{
			{Name: "Vercel 部署", Match: "DOMAIN-SUFFIX", Pattern: "vercel.com", Action: "PROXY"},
		},
	}

	eng := NewEngine(cfg)

	if res := eng.Match("api.openai.com"); res.Action != ActionProxy || res.ServerID != "srv-us" || res.RuleName != "OpenAI 专用" {
		t.Fatalf("expected api.openai.com -> PROXY via srv-us (OpenAI 专用), got %+v", res)
	}
	if res := eng.Match("antigravity.google"); res.Action != ActionProxy || res.ServerID != "" {
		t.Fatalf("expected antigravity.google -> PROXY via active server, got %+v", res)
	}
	if res := eng.Match("app.vercel.com"); res.Action != ActionProxy || res.RuleName != "Vercel 部署" {
		t.Fatalf("expected app.vercel.com -> PROXY (Vercel 部署), got %+v", res)
	}
	if res := eng.Match("www.baidu.cn"); res.Action != ActionDirect {
		t.Fatalf("expected www.baidu.cn -> DIRECT, got %+v", res)
	}
	if res := eng.Match("example.org"); res.Action != ActionDirect {
		t.Fatalf("expected example.org -> DIRECT, got %+v", res)
	}
	if res := eng.Match("127.0.0.1"); res.Action != ActionDirect {
		t.Fatalf("expected 127.0.0.1 -> DIRECT, got %+v", res)
	}
}

func TestWildcardMatching(t *testing.T) {
	cfg := config.Config{
		RoutingMode: "rule",
		Servers: []config.ServerNode{
			{ID: "srv-kr", Name: "节点 A", Host: "203.0.113.10", Port: 22, Username: "root"},
			{ID: "srv-jp", Name: "日本", Host: "5.6.7.8", Port: 22, Username: "root"},
		},
		ActiveServerID: "srv-kr",
		HostRoutes: []config.HostRoute{
			{Name: "Google 全域", Pattern: "*.google.*", Match: "WILDCARD", ServerID: "srv-jp"},
		},
		NamedRules: []config.NamedRule{
			{Name: "OpenAI 泛解析", Match: "WILDCARD", Pattern: "*.openai.com", Action: "PROXY"},
			{Name: "API 子域", Match: "WILDCARD", Pattern: "api-*.example.com", Action: "PROXY"},
			{Name: "GitHub 泛解析", Match: "DOMAIN-SUFFIX", Pattern: ".github.com", Action: "PROXY"},
			{Name: "Claude 关键字", Match: "WILDCARD", Pattern: "*claude*", Action: "PROXY"},
		},
	}

	eng := NewEngine(cfg)

	cases := []struct {
		host     string
		action   Action
		serverID string
		ruleName string
	}{
		{"maps.google.co.jp", ActionProxy, "srv-jp", "Google 全域"},
		{"www.google.com", ActionProxy, "srv-jp", "Google 全域"},
		{"openai.com", ActionProxy, "", "OpenAI 泛解析"},
		{"api.openai.com", ActionProxy, "", "OpenAI 泛解析"},
		{"api-v2.example.com", ActionProxy, "", "API 子域"},
		{"web.example.com", ActionDirect, "", "默认直连"},
		{"github.com", ActionProxy, "", "GitHub 泛解析"},
		{"gist.github.com", ActionProxy, "", "GitHub 泛解析"},
		{"api.claude.ai", ActionProxy, "", "Claude 关键字"},
	}

	for _, tc := range cases {
		res := eng.Match(tc.host)
		if res.Action != tc.action || res.ServerID != tc.serverID || res.RuleName != tc.ruleName {
			t.Errorf("Match(%q) = %+v, want action=%s serverID=%q ruleName=%q", tc.host, res, tc.action, tc.serverID, tc.ruleName)
		}
	}
}

func TestTopToBottomRulePriority(t *testing.T) {
	cfg := config.Config{
		RoutingMode: "rule",
		Servers: []config.ServerNode{
			{ID: "srv-kr", Name: "节点 A", Host: "203.0.113.10", Port: 22, Username: "root"},
			{ID: "srv-us", Name: "美国", Host: "1.2.3.4", Port: 22, Username: "root"},
		},
		ActiveServerID: "srv-kr",
		NamedRules: []config.NamedRule{
			{Name: "OpenAI 状态页直连", Match: "DOMAIN", Pattern: "status.openai.com", Action: "DIRECT"},
			{Name: "OpenAI 走美国", Match: "WILDCARD", Pattern: "*.openai.com", Action: "PROXY", ServerID: "srv-us"},
			{Name: "已停用规则", Match: "DOMAIN", Pattern: "disabled.example.com", Action: "PROXY", Disabled: true},
		},
	}

	eng := NewEngine(cfg)

	if res := eng.Match("status.openai.com"); res.Action != ActionDirect || res.RuleName != "OpenAI 状态页直连" {
		t.Fatalf("expected status.openai.com -> DIRECT (top rule wins), got %+v", res)
	}
	if res := eng.Match("api.openai.com"); res.Action != ActionProxy || res.ServerID != "srv-us" {
		t.Fatalf("expected api.openai.com -> PROXY via srv-us, got %+v", res)
	}
	if res := eng.Match("disabled.example.com"); res.Action != ActionDirect {
		t.Fatalf("expected disabled rule to be ignored, got %+v", res)
	}

	// Global mode bypasses all rules except localhost/LAN
	cfg.RoutingMode = "global"
	globalEng := NewEngine(cfg)
	if res := globalEng.Match("status.openai.com"); res.Action != ActionProxy || res.ServerID != "" || res.Rule != "GLOBAL" {
		t.Fatalf("expected global mode to route status.openai.com via default server, got %+v", res)
	}
	if res := globalEng.Match("127.0.0.1"); res.Action != ActionDirect {
		t.Fatalf("expected 127.0.0.1 -> DIRECT even in global mode, got %+v", res)
	}
}
