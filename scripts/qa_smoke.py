#!/usr/bin/env python3
"""
Butch Link Strict 4-Layer QA & Smoke Test Suite
Runs:
  Layer 1: Privacy, hygiene & static code invariants
  Layer 2: Real macOS WKWebView headless UI DOM functional tests (isolated port 18198)
  Layer 3: Go unit & integration tests (if `go` is installed)
  Layer 4: Non-intrusive live instance smoke checks (if Butch Link is running on 18088)
"""
import http.server
import json
import os
import re
import shutil
import socketserver
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RESULTS = []


def record(layer, name, ok, detail=""):
    RESULTS.append((layer, name, ok, detail))
    icon = "PASS" if ok else "FAIL"
    msg = f"[{icon}] ({layer}) {name}"
    if detail:
        msg += f" — {detail}"
    print(msg)


# ==============================================================================
# Layer 1: Privacy, Hygiene & Static Code Invariants
# ==============================================================================
def run_layer1():
    tracked = subprocess.check_output(["git", "ls-files"], cwd=ROOT, text=True).splitlines()
    bad_patterns = [
        ("personal_ip", re.compile(r"43\.108\.39\.123")),
        ("private_key", re.compile(r"BEGIN OPENSSH PRIVATE KEY")),
        ("local_home", re.compile(r"/Users/anis/")),
    ]
    leaks = []
    for rel in tracked:
        if rel.endswith((".png", ".jpg", ".mp4", ".syso", ".ico", ".icns")) or rel == "scripts/qa_smoke.py":
            continue
        p = os.path.join(ROOT, rel)
        try:
            with open(p, "r", encoding="utf-8", errors="ignore") as f:
                txt = f.read()
            for label, pat in bad_patterns:
                if label == "private_key" and rel.endswith("_test.go"):
                    continue
                if pat.search(txt):
                    leaks.append(f"{rel}:{label}")
        except OSError:
            pass
    record("L1-Privacy", "Zero personal IP / private key / home path leaks in repo", len(leaks) == 0, ", ".join(leaks) or f"scanned {len(tracked)} files")

    # Static invariants
    with open(os.path.join(ROOT, "internal/sysproxy/sysproxy_darwin.go"), encoding="utf-8") as f:
        sp = f.read()
    record(
        "L1-Static",
        "macOS sysproxy disables SOCKS5 & PAC to avoid local DNS poisoning",
        "-setsocksfirewallproxystate" in sp and "-setautoproxystate" in sp and "darwin && !ios" in sp,
    )

    with open(os.path.join(ROOT, "internal/tray/tray.go"), encoding="utf-8") as f:
        tr = f.read()
    record(
        "L1-Static",
        "Tray menu synced with unified 3-mode selector",
        '"规则分流"' in tr and '"全局代理"' in tr and '"仅指定应用"' in tr and "mSysProxy" not in tr,
    )

    with open(os.path.join(ROOT, "internal/ui/server.go"), encoding="utf-8") as f:
        sv = f.read()
    record(
        "L1-Static",
        "App launch endpoints allowed alongside system proxy",
        "当前已开启系统代理，无法配置指定应用注入" not in sv and "无法使用指定应用独立注入" not in sv,
    )


# ==============================================================================
# Layer 2: Real WKWebView Headless UI Functional Tests (isolated port 18198)
# ==============================================================================
def run_layer2():
    if sys.platform != "darwin" or not shutil.which("swift"):
        record("L2-UI", "WKWebView UI smoke skipped (non-macOS)", True)
        return

    ui_html_path = os.path.join(ROOT, "internal/ui/index.html")
    logo_path = os.path.join(ROOT, "internal/ui/logo.png")
    with open(ui_html_path, "rb") as f:
        html_bytes = f.read()
    with open(logo_path, "rb") as f:
        logo_bytes = f.read()

    state = {
        "cfg": {
            "servers": [{"id": "srv-1", "name": "首尔演示节点", "host": "203.0.113.10", "port": 22, "username": "root"}],
            "active_server_id": "srv-1",
            "target_apps": [{"id": "app-1", "name": "Antigravity", "path": "/Applications/Antigravity.app", "auto_launch": True}],
            "local_socks_port": 10808,
            "local_http_port": 10809,
            "set_system_proxy": True,
            "proxy_mode_chosen": True,
            "routing_mode": "rule",
            "enabled_presets": ["antigravity", "cn_direct"],
            "named_rules": [{"name": "OpenAI", "match": "WILDCARD", "pattern": "*.openai.com", "action": "PROXY"}],
        }
    }

    class MockHandler(http.server.BaseHTTPRequestHandler):
        def log_message(self, format, *args):
            pass

        def send_json(self, code, obj):
            data = json.dumps(obj).encode("utf-8")
            self.send_response(code)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def do_GET(self):
            if self.path == "/" or self.path.startswith("/?"):
                self.send_response(200)
                self.send_header("Content-Type", "text/html; charset=utf-8")
                self.end_headers()
                self.wfile.write(html_bytes)
            elif self.path.startswith("/logo.png"):
                self.send_response(200)
                self.send_header("Content-Type", "image/png")
                self.end_headers()
                self.wfile.write(logo_bytes)
            elif self.path == "/api/status":
                self.send_json(200, {
                    "status": {
                        "state": "connected",
                        "http_addr": "127.0.0.1:10809",
                        "socks_addr": "127.0.0.1:10808",
                        "routing_mode": state["cfg"]["routing_mode"],
                        "active_server_name": "首尔演示节点",
                        "active_latency_ms": 58,
                        "last_rule_name": "Google AI / Antigravity",
                        "logs": [{"time": "12:00:00", "level": "success", "message": "已连接"}],
                        "recent_conns": [],
                    },
                    "config": state["cfg"],
                    "presets": [{"id": "antigravity", "name": "Google AI / Antigravity", "desc": "Gemini & Antigravity"}],
                    "key_exists": True,
                    "os": "darwin",
                    "arch": "arm64",
                    "mobile": False,
                })
            elif self.path == "/api/key":
                self.send_json(200, {"public_key": "ssh-ed25519 AAAADemo butch-link", "deploy_command": "echo demo"})
            elif self.path == "/api/servers/ping":
                self.send_json(200, {"results": [{"id": "srv-1", "ok": True, "latency_ms": 58}]})
            elif self.path == "/api/apps/scan":
                self.send_json(200, {"apps": [{"name": "Antigravity", "path": "/Applications/Antigravity.app"}]})
            elif self.path == "/api/check":
                self.send_json(200, {"results": [{"name": "Google AI", "ok": True, "status": 200, "latency_ms": 62}]})
            else:
                self.send_json(404, {"error": "not found"})

        def do_POST(self):
            n = int(self.headers.get("Content-Length", "0"))
            raw = self.rfile.read(n).decode("utf-8") if n else "{}"
            body = json.loads(raw or "{}")
            if self.path == "/api/config":
                state["cfg"].update(body)
                self.send_json(200, {"ok": True, "config": state["cfg"]})
            else:
                self.send_json(200, {"ok": True, "config": state["cfg"]})

    socketserver.TCPServer.allow_reuse_address = True
    httpd = socketserver.TCPServer(("127.0.0.1", 18198), MockHandler)
    t = threading.Thread(target=httpd.serve_forever, daemon=True)
    t.start()

    swift_code = r'''
import Cocoa
import WebKit

class Tester: NSObject, WKNavigationDelegate {
    let webView: WKWebView
    init(webView: WKWebView) { self.webView = webView }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) {
            let js = """
            const out = [];
            const assert = (name, cond, detail) => out.push({name, ok: !!cond, detail: detail || ''});
            const wait = (ms) => new Promise(r => setTimeout(r, ms));
            const vis = (id) => {
              const el = document.getElementById(id);
              return el && getComputedStyle(el).display !== 'none';
            };

            await wait(300);
            assert('1. Default 规则分流 mode active', document.getElementById('modeRule').classList.contains('active'));
            assert('2. Rules nav & matched-rule metric visible in 规则分流', vis('nav-rules') && vis('lastRuleMetric'));
            assert('3. App launch card visible in 规则分流 (Antigravity fix)', vis('appInjectCard') && !vis('appRulesWrap'));

            await runCheck();
            await wait(200);
            assert('4. Speed test grid opens on click', vis('epGrid'));

            switchTab('rules', document.getElementById('nav-rules'));
            await selectUnifiedMode('global');
            await wait(250);
            assert('5. 全局代理 hides nav-rules, lastRuleMetric, epGrid', !vis('nav-rules') && !vis('lastRuleMetric') && !vis('epGrid'));
            assert('6. 全局代理 auto-returns to Home pane', document.getElementById('pane-home').classList.contains('active'));
            assert('7. App launch card stays available in 全局代理', vis('appInjectCard'));

            await selectUnifiedMode('app');
            await wait(250);
            assert('8. 仅指定应用 hides nav-rules & lastRuleMetric by default', !vis('nav-rules') && !vis('lastRuleMetric'));
            assert('9. 仅指定应用 shows appRulesWrap checkbox', vis('appRulesWrap'));

            await toggleAppUseRules(true);
            await wait(250);
            assert('10. Enabling in-app rules restores nav-rules & lastRuleMetric', vis('nav-rules') && vis('lastRuleMetric'));

            await selectUnifiedMode('rule');
            await wait(250);
            assert('11. Returning to 规则分流 restores clean rule state', document.getElementById('modeRule').classList.contains('active') && vis('nav-rules') && !vis('appRulesWrap'));

            return JSON.stringify(out);
            """
            webView.callAsyncJavaScript(js, arguments: [:], in: nil, in: .page) { result in
                switch result {
                case .success(let val):
                    if let s = val as? String { print(s) }
                case .failure(let err):
                    fputs("JS_ERROR: \(err)\n", stderr)
                    exit(2)
                }
                NSApp.terminate(nil)
            }
        }
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.prohibited)
let cfg = WKWebViewConfiguration()
let wv = WKWebView(frame: NSRect(x: 0, y: 0, width: 1100, height: 760), configuration: cfg)
let tester = Tester(webView: wv)
wv.navigationDelegate = tester
wv.load(URLRequest(url: URL(string: "http://127.0.0.1:18198/")!))
DispatchQueue.main.asyncAfter(deadline: .now() + 15.0) {
    fputs("TIMEOUT\n", stderr)
    exit(3)
}
app.run()
'''
    with tempfile.NamedTemporaryFile("w", suffix=".swift", delete=False) as tf:
        tf.write(swift_code)
        swift_path = tf.name

    try:
        proc = subprocess.run(["swift", swift_path], capture_output=True, text=True, timeout=30)
        if proc.returncode != 0:
            record("L2-UI", "WKWebView functional suite execution", False, proc.stderr.strip()[:200])
        else:
            checks = json.loads(proc.stdout.strip().splitlines()[-1])
            for c in checks:
                record("L2-UI", c["name"], c["ok"], c.get("detail", ""))
    except Exception as e:
        record("L2-UI", "WKWebView functional suite execution", False, str(e))
    finally:
        httpd.shutdown()
        httpd.server_close()
        try:
            os.remove(swift_path)
        except OSError:
            pass


# ==============================================================================
# Layer 3: Go Unit & Integration Tests (when `go` toolchain is available)
# ==============================================================================
def run_layer3():
    go_bin = shutil.which("go")
    if not go_bin:
        record("L3-GoTest", "Local `go` not installed (runs in GitHub Actions CI)", True, "skipped locally")
        return
    proc = subprocess.run([go_bin, "test", "-v", "./..."], cwd=ROOT, capture_output=True, text=True)
    record("L3-GoTest", "go test -v ./...", proc.returncode == 0, "all Go tests passed" if proc.returncode == 0 else proc.stdout[-300:])


# ==============================================================================
# Layer 4: Non-Intrusive Live Instance Smoke Check (port 18088)
# ==============================================================================
def run_layer4():
    try:
        req = urllib.request.Request("http://127.0.0.1:18088/api/status")
        with urllib.request.urlopen(req, timeout=3) as resp:
            data = json.loads(resp.read().decode("utf-8"))
    except Exception:
        record("L4-Live", "Local Butch Link instance not running on 18088", True, "skipped live checks")
        return

    st = data.get("status", {})
    cfg = data.get("config", {})
    record("L4-Live", "Live /api/status reachable", True, f"state={st.get('state')} mode={cfg.get('routing_mode')} sysproxy={cfg.get('set_system_proxy')}")

    # CSRF check against live instance
    csrf_ok = False
    try:
        bad_req = urllib.request.Request("http://127.0.0.1:18088/api/status", headers={"Host": "evil.example.com"})
        urllib.request.urlopen(bad_req, timeout=3)
    except urllib.error.HTTPError as e:
        csrf_ok = (e.code == 403)
    except Exception:
        pass
    record("L4-Live", "Live CSRF Host guard returns 403", csrf_ok)

    # Check macOS scutil --proxy hygiene
    if sys.platform == "darwin":
        sc = subprocess.check_output(["scutil", "--proxy"], text=True)
        socks_on = "SOCKSEnable : 1" in sc
        pac_on = "ProxyAutoConfigEnable : 1" in sc
        record("L4-Live", "macOS system proxy free of SOCKS5/PAC DNS-poisoning residue", not socks_on and not pac_on,
               f"SOCKS={'ON' if socks_on else 'OFF'}, PAC={'ON' if pac_on else 'OFF'}")

    # Test live HTTP proxy if connected (using generativelanguage.googleapis.com which is in default preset)
    if st.get("state") == "connected":
        hp = cfg.get("local_http_port", 10809)
        p = subprocess.run(
            ["curl", "-x", f"http://127.0.0.1:{hp}", "-sS", "-o", "/dev/null", "-w", "%{http_code} %{time_total}s", "--max-time", "10", "https://generativelanguage.googleapis.com"],
            capture_output=True, text=True,
        )
        code = (p.stdout.strip().split() or ["000"])[0]
        ok = (p.returncode == 0 and code in ("200", "204", "301", "302", "400", "401", "403", "404"))
        record("L4-Live", f"Live HTTP proxy (127.0.0.1:{hp}) -> generativelanguage.googleapis.com", ok, p.stdout.strip() or p.stderr.strip())


if __name__ == "__main__":
    print("=== Butch Link Strict QA & Smoke Test Suite ===\n")
    run_layer1()
    run_layer2()
    run_layer3()
    run_layer4()

    passed = sum(1 for _, _, ok, _ in RESULTS if ok)
    failed = sum(1 for _, _, ok, _ in RESULTS if not ok)
    print(f"\n=== SUMMARY: {passed} PASSED, {failed} FAILED (Total {len(RESULTS)}) ===")
    sys.exit(1 if failed else 0)
