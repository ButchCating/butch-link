//go:build darwin && !ios

package sysproxy

import (
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

var (
	mu              sync.Mutex
	enabledServices []string
)

func activeNetworkServices() []string {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return []string{"Wi-Fi"}
	}
	var active []string
	for _, line := range strings.Split(string(out), "\n") {
		svc := strings.TrimSpace(line)
		if svc == "" || strings.HasPrefix(svc, "An asterisk") || strings.HasPrefix(svc, "*") {
			continue
		}
		lower := strings.ToLower(svc)
		if strings.Contains(lower, "tailscale") || strings.Contains(lower, "bridge") || strings.Contains(lower, "jtag") || strings.Contains(lower, "serial") {
			continue
		}
		info, err := exec.Command("networksetup", "-getinfo", svc).Output()
		if err != nil {
			continue
		}
		infoStr := string(info)
		// Only configure interfaces that currently have an IPv4 address (or Wi-Fi as fallback)
		if strings.Contains(infoStr, "IP address:") && !strings.Contains(infoStr, "IP address: none") {
			active = append(active, svc)
		}
	}
	if len(active) == 0 {
		return []string{"Wi-Fi"}
	}
	return active
}

func Enable(httpPort, socksPort int) error {
	mu.Lock()
	defer mu.Unlock()

	services := activeNetworkServices()
	hp := strconv.Itoa(httpPort)

	var firstErr error
	for _, svc := range services {
		// Disable PAC and SOCKS5 system proxy so macOS/Safari/CFNetwork always use
		// HTTP/HTTPS CONNECT proxy (which passes hostnames instead of locally-poisoned DNS IPs).
		_ = exec.Command("networksetup", "-setautoproxystate", svc, "off").Run()
		_ = exec.Command("networksetup", "-setsocksfirewallproxystate", svc, "off").Run()

		if err := exec.Command("networksetup", "-setwebproxy", svc, "127.0.0.1", hp).Run(); err != nil && firstErr == nil {
			firstErr = err
		}
		_ = exec.Command("networksetup", "-setwebproxystate", svc, "on").Run()
		if err := exec.Command("networksetup", "-setsecurewebproxy", svc, "127.0.0.1", hp).Run(); err != nil && firstErr == nil {
			firstErr = err
		}
		_ = exec.Command("networksetup", "-setsecurewebproxystate", svc, "on").Run()
		_ = exec.Command("networksetup", "-setproxybypassdomains", svc,
			"localhost", "127.0.0.1", "*.local", "169.254/16", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
		).Run()
	}
	enabledServices = services
	return firstErr
}

func Disable() error {
	mu.Lock()
	defer mu.Unlock()

	services := enabledServices
	if len(services) == 0 {
		services = activeNetworkServices()
	}
	for _, svc := range services {
		_ = exec.Command("networksetup", "-setwebproxystate", svc, "off").Run()
		_ = exec.Command("networksetup", "-setsecurewebproxystate", svc, "off").Run()
		_ = exec.Command("networksetup", "-setsocksfirewallproxystate", svc, "off").Run()
	}
	enabledServices = nil
	return nil
}

// CleanCache forcefully turns off HTTP/HTTPS/SOCKS/AutoProxy (PAC) on all non-disabled
// macOS network services and flushes the local DNS cache to clear stale proxy residue.
func CleanCache() ([]string, error) {
	mu.Lock()
	defer mu.Unlock()

	var actions []string
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			svc := strings.TrimSpace(line)
			if svc == "" || strings.HasPrefix(svc, "An asterisk") || strings.HasPrefix(svc, "*") {
				continue
			}
			_ = exec.Command("networksetup", "-setwebproxystate", svc, "off").Run()
			_ = exec.Command("networksetup", "-setsecurewebproxystate", svc, "off").Run()
			_ = exec.Command("networksetup", "-setsocksfirewallproxystate", svc, "off").Run()
			_ = exec.Command("networksetup", "-setautoproxystate", svc, "off").Run()
			actions = append(actions, "已重置网卡代理状态: "+svc)
		}
	}
	enabledServices = nil

	if err := exec.Command("dscacheutil", "-flushcache").Run(); err == nil {
		actions = append(actions, "已刷新系统 DNS 缓存 (dscacheutil)")
	}
	return actions, nil
}

// CleanIfPointingTo checks if macOS system proxy was left pointing to Butch Link's own
// ports after an unexpected crash/kill, and turns it off without touching other proxy apps.
func CleanIfPointingTo(httpPort, socksPort int) {
	out, err := exec.Command("scutil", "--proxy").Output()
	if err != nil {
		return
	}
	s := string(out)
	hp := "HTTPPort : " + strconv.Itoa(httpPort)
	sp := "SOCKSPort : " + strconv.Itoa(socksPort)
	if strings.Contains(s, "127.0.0.1") && (strings.Contains(s, hp) || strings.Contains(s, sp)) {
		_ = Disable()
	}
}
