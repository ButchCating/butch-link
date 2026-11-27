package applaunch

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type DiscoveredApp struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ScanInstalledApps discovers installed desktop apps so users can pick from a dropdown
// instead of typing paths manually.
func ScanInstalledApps() []DiscoveredApp {
	seen := make(map[string]bool)
	var apps []DiscoveredApp

	add := func(name, path string) {
		lower := strings.ToLower(name)
		if name == "" || seen[lower] || strings.Contains(lower, "butch link") {
			return
		}
		seen[lower] = true
		apps = append(apps, DiscoveredApp{Name: name, Path: path})
	}

	switch runtime.GOOS {
	case "darwin":
		dirs := []string{"/Applications"}
		if home, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, filepath.Join(home, "Applications"))
		}
		for _, dir := range dirs {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".app") {
					name := strings.TrimSuffix(e.Name(), ".app")
					add(name, filepath.Join(dir, e.Name()))
				}
			}
		}
	case "windows":
		dirs := []string{
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"),
			os.Getenv("ProgramFiles"),
			os.Getenv("ProgramFiles(x86)"),
		}
		for _, root := range dirs {
			if root == "" {
				continue
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				subDir := filepath.Join(root, e.Name())
				subEntries, err := os.ReadDir(subDir)
				if err != nil {
					continue
				}
				for _, se := range subEntries {
					if !se.IsDir() && strings.HasSuffix(strings.ToLower(se.Name()), ".exe") {
						low := strings.ToLower(se.Name())
						if strings.Contains(low, "unins") || strings.Contains(low, "update") || strings.Contains(low, "helper") {
							continue
						}
						name := strings.TrimSuffix(se.Name(), filepath.Ext(se.Name()))
						add(name, filepath.Join(subDir, se.Name()))
					}
				}
			}
		}
	}

	sort.Slice(apps, func(i, j int) bool {
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})
	return apps
}
