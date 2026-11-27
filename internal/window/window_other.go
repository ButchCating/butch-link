//go:build !darwin

package window

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func Open(url string) {
	if runtime.GOOS == "windows" {
		// Prefer standalone app window via built-in Edge or Chrome (no address bar/tabs)
		candidates := []string{
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
		}
		profileDir := filepath.Join(os.TempDir(), "antigravity-link-ui")
		for _, bin := range candidates {
			if bin != "" {
				if _, err := os.Stat(bin); err == nil {
					cmd := exec.Command(bin,
						"--app="+url,
						"--window-size=820,600",
						"--user-data-dir="+profileDir,
					)
					_ = cmd.Start()
					return
				}
			}
		}
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		return
	}
	_ = exec.Command("xdg-open", url).Start()
}
