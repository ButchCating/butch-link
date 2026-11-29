package applaunch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"antigravity-link/internal/config"
)

var cfBundleExecRe = regexp.MustCompile(`<key>CFBundleExecutable</key>\s*<string>([^<]+)</string>`)

// ResolveExecutable resolves a macOS .app bundle path to its inner executable,
// or returns the expanded path directly on Windows/Linux.
func ResolveExecutable(rawPath string) (string, error) {
	p := config.ExpandPath(rawPath)
	if p == "" {
		return "", fmt.Errorf("应用路径为空")
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("未找到应用程序 (%s)", p)
	}
	if runtime.GOOS == "darwin" && info.IsDir() && strings.HasSuffix(strings.ToLower(p), ".app") {
		plistPath := filepath.Join(p, "Contents", "Info.plist")
		macOSDir := filepath.Join(p, "Contents", "MacOS")

		// 1. Try PlistBuddy (supports both XML and Apple binary plists)
		if out, err := exec.Command("/usr/libexec/PlistBuddy", "-c", "Print :CFBundleExecutable", plistPath).Output(); err == nil {
			exe := strings.TrimSpace(string(out))
			if exe != "" {
				cand := filepath.Join(macOSDir, exe)
				if _, err := os.Stat(cand); err == nil {
					return cand, nil
				}
			}
		}

		// 2. Fallback: XML regex on Info.plist
		if data, err := os.ReadFile(plistPath); err == nil {
			if m := cfBundleExecRe.FindSubmatch(data); len(m) == 2 {
				cand := filepath.Join(macOSDir, string(m[1]))
				if _, err := os.Stat(cand); err == nil {
					return cand, nil
				}
			}
		}

		// 3. Fallback: executable matching the .app bundle name (e.g. Muse.app -> Contents/MacOS/Muse)
		appBase := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		if appBase != "" {
			cand := filepath.Join(macOSDir, appBase)
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				return cand, nil
			}
		}

		// 4. Fallback: largest non-helper executable in Contents/MacOS (avoids CrashpadHandler, etc.)
		if entries, err := os.ReadDir(macOSDir); err == nil {
			var bestPath string
			var bestSize int64 = -1
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				nameLower := strings.ToLower(e.Name())
				if strings.HasSuffix(nameLower, ".dylib") || strings.Contains(nameLower, "crashpad") || strings.Contains(nameLower, "helper") {
					continue
				}
				if fi, err := e.Info(); err == nil && fi.Size() > bestSize {
					bestSize = fi.Size()
					bestPath = filepath.Join(macOSDir, e.Name())
				}
			}
			if bestPath != "" {
				return bestPath, nil
			}
			for _, e := range entries {
				if !e.IsDir() {
					return filepath.Join(macOSDir, e.Name()), nil
				}
			}
		}
		return "", fmt.Errorf("无法在 %s/Contents/MacOS 中找到可执行文件", p)
	}
	return p, nil
}

// isChromiumOrElectronApp checks whether an app bundle uses Chromium/Electron
// and therefore understands --proxy-server / --proxy-bypass-list CLI flags.
// Non-Chromium native apps (Swift/Cocoa/Qt/etc.) may reject unknown CLI flags,
// so they only receive HTTP_PROXY/HTTPS_PROXY/ALL_PROXY environment variables.
func isChromiumOrElectronApp(rawPath, binPath string) bool {
	lower := strings.ToLower(rawPath + " " + binPath)
	for _, kw := range []string{"chrome", "chromium", "edge", "brave", "arc", "vivaldi", "opera", "electron", "cursor", "antigravity", "code", "obsidian", "discord", "slack", "postman", "windsurf"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(rawPath), ".app") {
		p := config.ExpandPath(rawPath)
		for _, sub := range []string{
			filepath.Join(p, "Contents", "Frameworks", "Electron Framework.framework"),
			filepath.Join(p, "Contents", "Frameworks", "Chromium Embedded Framework.framework"),
			filepath.Join(p, "Contents", "Frameworks", "Google Chrome Framework.framework"),
			filepath.Join(p, "Contents", "Frameworks", "Microsoft Edge Framework.framework"),
			filepath.Join(p, "Contents", "Resources", "app.asar"),
		} {
			if _, err := os.Stat(sub); err == nil {
				return true
			}
		}
	}
	return false
}

// Launch starts a target application with isolated proxy environment variables and flags
// pointing to Butch Link's local HTTP/SOCKS5 ports, without touching system proxy.
func Launch(app config.TargetApp, httpPort, socksPort int) error {
	binPath, err := ResolveExecutable(app.Path)
	if err != nil {
		return err
	}

	httpProxy := fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	socksProxy := fmt.Sprintf("socks5://127.0.0.1:%d", socksPort)
	noProxy := "127.0.0.1,localhost,::1"

	var args []string
	if isChromiumOrElectronApp(app.Path, binPath) {
		args = []string{
			"--proxy-server=" + httpProxy,
			"--proxy-bypass-list=127.0.0.1;localhost;::1",
		}
	}

	cmd := exec.Command(binPath, args...)
	env := os.Environ()
	env = setEnv(env, "HTTP_PROXY", httpProxy)
	env = setEnv(env, "HTTPS_PROXY", httpProxy)
	env = setEnv(env, "http_proxy", httpProxy)
	env = setEnv(env, "https_proxy", httpProxy)
	env = setEnv(env, "ALL_PROXY", socksProxy)
	env = setEnv(env, "all_proxy", socksProxy)
	env = setEnv(env, "NO_PROXY", noProxy)
	env = setEnv(env, "no_proxy", noProxy)
	cmd.Env = env

	if err := cmd.Start(); err != nil {
		// Fallback on macOS (e.g. strict App Sandbox / MAS apps that require LaunchServices)
		if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(app.Path), ".app") {
			fb := exec.Command("open", "-a", config.ExpandPath(app.Path))
			fb.Env = env
			if fbErr := fb.Start(); fbErr == nil {
				return nil
			}
		}
		return fmt.Errorf("启动「%s」失败: %w", app.Name, err)
	}
	return nil
}

func setEnv(env []string, key, val string) []string {
	prefix := key + "="
	for i, e := range env {
		if strings.HasPrefix(e, prefix) {
			env[i] = prefix + val
			return env
		}
	}
	return append(env, prefix+val)
}
