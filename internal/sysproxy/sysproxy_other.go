//go:build (!darwin || ios) && !windows

package sysproxy

func Enable(httpPort, socksPort int) error        { return nil }
func Disable() error                              { return nil }
func CleanCache() ([]string, error)               { return []string{"当前系统无需清理"}, nil }
func CleanIfPointingTo(httpPort, socksPort int)   {}
