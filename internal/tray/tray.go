package tray

import (
	"fmt"

	"antigravity-link/internal/config"
	"antigravity-link/internal/tunnel"
	"fyne.io/systray"
)

type Callbacks struct {
	OnOpenWindow func()
	OnQuit       func()
}

func Run(mgr *tunnel.Manager, cb Callbacks) {
	systray.Run(func() {
		systray.SetIcon(iconGray)
		systray.SetTooltip("Butch Link · 通用 SSH 分流工具")

		mStatus := systray.AddMenuItem("状态: ○ 未连接", "当前链路状态")
		mStatus.Disable()
		mNode := systray.AddMenuItem("节点: --", "当前默认节点")
		mNode.Disable()
		mRule := systray.AddMenuItem("规则: --", "当前命中目标规则")
		mRule.Disable()
		mLatency := systray.AddMenuItem("延迟: --", "当前网络到节点延迟")
		mLatency.Disable()

		systray.AddSeparator()
		mOpen := systray.AddMenuItem("打开控制窗口", "打开 Butch Link 面板")
		mToggle := systray.AddMenuItem("连接链路", "连接或断开当前节点")
		mSysProxy := systray.AddMenuItemCheckbox("连接时设为系统代理", "自动将系统代理指向 Butch Link，断开时自动还原", mgr.GetConfig().SetSystemProxy)
		systray.AddSeparator()

		mRuleMode := systray.AddMenuItemCheckbox("智能分流模式", "仅命中规则的流量走链路", mgr.GetConfig().RoutingMode != "global")
		mGlobalMode := systray.AddMenuItemCheckbox("全局隧道模式", "本地代理端口所有流量走链路", mgr.GetConfig().RoutingMode == "global")
		systray.AddSeparator()

		mQuit := systray.AddMenuItem("退出 Butch Link", "断开链路并退出")

		updateUI := func(st tunnel.State) {
			cfg := mgr.GetConfig()
			full := mgr.Status()
			modeLabel := "智能分流"
			if cfg.RoutingMode == "global" {
				modeLabel = "全局"
				mRuleMode.Uncheck()
				mGlobalMode.Check()
			} else {
				mRuleMode.Check()
				mGlobalMode.Uncheck()
			}

			if cfg.SetSystemProxy {
				mSysProxy.Check()
			} else {
				mSysProxy.Uncheck()
			}

			activeName := full.ActiveName
			if activeName == "" {
				activeName = "--"
			}
			ruleLabel := full.LastRuleName
			if ruleLabel == "" {
				if cfg.RoutingMode == "global" {
					ruleLabel = "全局模式"
				} else {
					ruleLabel = "等待流量命中"
				}
			}
			latLabel := "--"
			if full.ActiveLatencyMs > 0 {
				latLabel = fmt.Sprintf("%d ms", full.ActiveLatencyMs)
			}

			switch st {
			case tunnel.StateConnected:
				systray.SetIcon(iconGreen)
				mStatus.SetTitle("状态: ● 已连接 (" + modeLabel + ")")
				mNode.SetTitle("节点: " + activeName)
				mRule.SetTitle("规则: " + ruleLabel)
				mLatency.SetTitle("延迟: " + latLabel)
				mNode.Show()
				mRule.Show()
				mLatency.Show()
				systray.SetTooltip(fmt.Sprintf("Butch Link · 已连接 | 节点: %s | 规则: %s | 延迟: %s", activeName, ruleLabel, latLabel))
				mToggle.SetTitle("断开链路")
			case tunnel.StateConnecting, tunnel.StateReconnecting:
				systray.SetIcon(iconYellow)
				mStatus.SetTitle("状态: ◐ 连接中...")
				mNode.SetTitle("节点: " + activeName)
				mRule.SetTitle("规则: --")
				mLatency.SetTitle("延迟: 测速中...")
				mNode.Show()
				mRule.Hide()
				mLatency.Hide()
				systray.SetTooltip("Butch Link · 连接中: " + activeName)
				mToggle.SetTitle("断开链路")
			case tunnel.StateError:
				systray.SetIcon(iconGray)
				mStatus.SetTitle("状态: ✕ 连接异常")
				mNode.Hide()
				mRule.Hide()
				mLatency.Hide()
				systray.SetTooltip("Butch Link · 连接异常")
				mToggle.SetTitle("重新连接")
			default:
				systray.SetIcon(iconGray)
				mStatus.SetTitle("状态: ○ 未连接")
				mNode.SetTitle("节点: " + activeName)
				mNode.Show()
				mRule.Hide()
				mLatency.Hide()
				systray.SetTooltip("Butch Link · 未连接")
				mToggle.SetTitle("连接链路")
			}
		}

		mgr.SetStateChangeCallback(updateUI)
		updateUI(mgr.Status().State)

		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					if cb.OnOpenWindow != nil {
						cb.OnOpenWindow()
					}
				case <-mToggle.ClickedCh:
					st := mgr.Status().State
					if st == tunnel.StateDisconnected || st == tunnel.StateError {
						_ = mgr.Start()
					} else {
						mgr.Stop()
					}
				case <-mSysProxy.ClickedCh:
					cfg := mgr.GetConfig()
					cfg.SetSystemProxy = !cfg.SetSystemProxy
					_ = config.Save(cfg)
					mgr.UpdateConfig(cfg)
					updateUI(mgr.Status().State)
				case <-mRuleMode.ClickedCh:
					cfg := mgr.GetConfig()
					cfg.RoutingMode = "rule"
					_ = config.Save(cfg)
					mgr.UpdateConfig(cfg)
					updateUI(mgr.Status().State)
				case <-mGlobalMode.ClickedCh:
					cfg := mgr.GetConfig()
					cfg.RoutingMode = "global"
					_ = config.Save(cfg)
					mgr.UpdateConfig(cfg)
					updateUI(mgr.Status().State)
				case <-mQuit.ClickedCh:
					if cb.OnQuit != nil {
						cb.OnQuit()
					}
					systray.Quit()
					return
				}
			}
		}()
	}, func() {
		mgr.Stop()
	})
}

func Quit() {
	systray.Quit()
}
