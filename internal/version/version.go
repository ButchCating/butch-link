package version

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Current is the application semantic version (overridden at build time via -ldflags).
var Current = "1.4.0"

const (
	Repo        = "ButchCating/butch-link"
	WebsiteURL  = "https://butchcating.github.io/butch-link/"
	RepoURL     = "https://github.com/ButchCating/butch-link"
	ReleasesURL = "https://github.com/ButchCating/butch-link/releases"
)

type UpdateInfo struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseURL     string `json:"release_url"`
	DownloadURL    string `json:"download_url,omitempty"`
	ReleaseNotes   string `json:"release_notes,omitempty"`
	PublishedAt    string `json:"published_at,omitempty"`
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CompareSemver returns 1 if a > b, -1 if a < b, 0 if equal.
func CompareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemver(s string) [3]int {
	s = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(s), "v"))
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}

// CheckLatest queries GitHub Releases latest tag. If localHTTPProxy is non-empty (e.g. "http://127.0.0.1:10809"),
// it tries through the proxy first so users behind restricted networks can check updates reliably,
// then falls back to direct connection if needed.
func CheckLatest(localHTTPProxy string) (*UpdateInfo, error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", Repo)

	var rel *ghRelease
	var lastErr error

	if localHTTPProxy != "" {
		rel, lastErr = fetchLatest(apiURL, localHTTPProxy)
	}
	if rel == nil {
		rel, lastErr = fetchLatest(apiURL, "")
	}
	if rel == nil {
		return nil, fmt.Errorf("检查更新失败: %v", lastErr)
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	curr := strings.TrimPrefix(strings.TrimSpace(Current), "v")
	relURL := rel.HTMLURL
	if relURL == "" {
		relURL = ReleasesURL
	}

	dlURL := pickAssetForPlatform(rel)
	return &UpdateInfo{
		CurrentVersion: curr,
		LatestVersion:  latest,
		HasUpdate:      CompareSemver(latest, curr) > 0,
		ReleaseURL:     relURL,
		DownloadURL:    dlURL,
		ReleaseNotes:   strings.TrimSpace(rel.Body),
		PublishedAt:    rel.PublishedAt,
	}, nil
}

func fetchLatest(apiURL, proxyStr string) (*ghRelease, error) {
	tr := &http.Transport{
		TLSHandshakeTimeout: 8 * time.Second,
	}
	if proxyStr != "" {
		if pu, err := url.Parse(proxyStr); err == nil {
			tr.Proxy = http.ProxyURL(pu)
		}
	}
	client := &http.Client{
		Transport: tr,
		Timeout:   10 * time.Second,
	}
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ButchLink/"+Current)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, fmt.Errorf("未找到发布版本信息")
	}
	return &rel, nil
}

func pickAssetForPlatform(rel *ghRelease) string {
	var wantSuffix string
	switch runtime.GOOS {
	case "darwin":
		wantSuffix = ".dmg"
	case "windows":
		wantSuffix = ".exe"
	case "android":
		wantSuffix = ".apk"
	case "ios":
		wantSuffix = ".ipa"
	}
	if wantSuffix == "" {
		return ""
	}
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), wantSuffix) {
			return a.BrowserDownloadURL
		}
	}
	return ""
}
