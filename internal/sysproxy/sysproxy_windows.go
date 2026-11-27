//go:build windows

package sysproxy

import (
	"fmt"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const (
	internetSettingsKey            = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	internetOptionSettingsChanged  = 39
	internetOptionRefresh          = 37
)

var (
	wininet              = syscall.NewLazyDLL("wininet.dll")
	procInternetSetOptW  = wininet.NewProc("InternetSetOptionW")
)

func notifyWinInet() {
	_, _, _ = procInternetSetOptW.Call(0, internetOptionSettingsChanged, 0, 0)
	_, _, _ = procInternetSetOptW.Call(0, internetOptionRefresh, 0, 0)
}

func Enable(httpPort, socksPort int) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	_ = k.SetDWordValue("ProxyEnable", 1)
	_ = k.SetStringValue("ProxyServer", fmt.Sprintf("127.0.0.1:%d", httpPort))
	_ = k.SetStringValue("ProxyOverride", "localhost;127.*;10.*;172.16.*;192.168.*;<local>")
	notifyWinInet()
	return nil
}

func Disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	_ = k.SetDWordValue("ProxyEnable", 0)
	notifyWinInet()
	return nil
}

// CleanCache disables WinINet proxy, clears stale PAC AutoConfigURL, refreshes WinINet,
// and flushes the Windows DNS cache.
func CleanCache() ([]string, error) {
	var actions []string
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err == nil {
		_ = k.SetDWordValue("ProxyEnable", 0)
		_ = k.DeleteValue("AutoConfigURL")
		_ = k.Close()
		notifyWinInet()
		actions = append(actions, "已关闭系统代理并清除残留 PAC 配置 (WinINet)")
	}
	if err := exec.Command("ipconfig", "/flushdns").Run(); err == nil {
		actions = append(actions, "已刷新系统 DNS 缓存 (ipconfig /flushdns)")
	}
	return actions, nil
}

func CleanIfPointingTo(httpPort, socksPort int) {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	enabled, _, _ := k.GetIntegerValue("ProxyEnable")
	server, _, _ := k.GetStringValue("ProxyServer")
	_ = k.Close()
	if enabled == 1 && server == fmt.Sprintf("127.0.0.1:%d", httpPort) {
		_ = Disable()
	}
}
