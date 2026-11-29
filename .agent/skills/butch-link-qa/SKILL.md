---
name: butch-link-qa
description: Strictly run self-check smoke tests, UI DOM functional tests, CSRF/privacy security checks, and live proxy diagnostics for Butch Link before or after any release.
---

# Butch Link Strict QA & Smoke Test Skill

Use this skill whenever the user asks to run smoke tests, functional tests, release self-checks, or verify Butch Link end-to-end.

## Strict 4-Layer Verification Procedure

Run the automated QA runner from the repository root:

```bash
python3 scripts/qa_smoke.py
```

The runner executes all 4 layers and exits non-zero if any assertion fails:

1. **Layer 1 — Privacy, Hygiene & Static Invariants**:
   - Verifies zero personal IPs, private keys, or local user paths in git-tracked files.
   - Verifies `sysproxy_darwin.go` disables PAC & SOCKS5 in macOS system proxy (preventing local DNS poisoning).
   - Verifies `tray.go` exposes the unified 3-mode menu (`规则分流` / `全局代理` / `仅指定应用`).
   - Verifies `server.go` allows app proxy launch in all desktop modes.
2. **Layer 2 — Headless `WKWebView` Real UI Functional Tests** (isolated port `18198`, never touches live `18088`):
   - Loads real `internal/ui/index.html` inside macOS `WKWebView`.
   - Verifies zero JS runtime/console errors.
   - Clicks through all 3 modes (`规则分流` → `全局代理` → `仅指定应用` → `应用内启用规则` → `规则分流`) and asserts exact DOM visibility of `#nav-rules`, `#lastRuleMetric`, `#epGrid`, `#appInjectCard`, `#appRulesWrap`, and auto-return to `#pane-home` when switching to global from the Rules tab.
3. **Layer 3 — Go Unit & Integration Tests** (runs automatically if `go` is installed, and always runs in GitHub Actions CI):
   - `go test -v ./...` covering rule engine, wildcard priority, AES-256-GCM `.butch` export/import, CSRF `Host`/`Origin` guard, and `/api/apps/*` in all modes.
4. **Layer 4 — Non-Intrusive Live Runtime Smoke Check** (read-only against `127.0.0.1:18088` if running):
   - Verifies live CSRF `403` rejection for spoofed `Host` headers.
   - Verifies `/api/status`, local HTTP/SOCKS5 listeners, macOS `scutil --proxy` hygiene, and real proxy reachability (`https://www.google.com/generate_204`).

## Reporting Format

Always report a concise table of PASS / FAIL results per layer and highlight any failed assertion or live environment warning (e.g., if the user is still running an older installed `.app` binary than HEAD).
