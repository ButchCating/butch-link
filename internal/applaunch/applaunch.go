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
		if data, err := os.ReadFile(plistPath); err == nil {
			if m := cfBundleExecRe.FindSubmatch(data); len(m) == 2 {
				cand := filepath.Join(p, "Contents", "MacOS", string(m[1]))
				if _, err := os.Stat(cand); err == nil {
					return cand, nil
				}
			}
		}
		// Fallback: first executable file in Contents/MacOS
		macOSDir := filepath.Join(p, "Contents", "MacOS")
		if entries, err := os.ReadDir(macOSDir); err == nil {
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

	args := []string{
		"--proxy-server=" + httpProxy,
		"--proxy-bypass-list=127.0.0.1;localhost;::1",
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
