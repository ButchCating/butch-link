<p align="center">
  <img src="assets/logo.png" width="92" alt="Butch Link Logo" />
</p>

<h1 align="center">Butch Link</h1>

<p align="center">
  <strong>用最基础的标准 SSH 协议，打造轻量、稳定的多节点开发链路</strong><br/>
  服务端零安装 · 跨平台原生托盘（macOS / Windows）· ~7 MB 单文件开箱即用
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Android%20%7C%20iOS-111215" alt="Platform" />
  <img src="https://img.shields.io/badge/Protocol-Standard%20SSH--2.0-10B981" alt="Protocol" />
</p>

<p align="center">
  <a href="https://butchcating.github.io/butch-link/"><strong>🌐 访问官方网站</strong></a>
  &nbsp;&nbsp;·&nbsp;&nbsp;
  <a href="https://butchcating.github.io/butch-link/#video"><strong>🎬 观看全功能视频演示</strong></a>
  &nbsp;&nbsp;·&nbsp;&nbsp;
  <a href="https://github.com/ButchCating/butch-link/releases"><strong>📦 下载最新版本</strong></a>
</p>

---

## 🎬 全功能视频演示（5 分 47 秒 · 1080p 中文旁白与字幕）

<p align="center">
  <a href="https://butchcating.github.io/butch-link/#video" title="点击前往官方网站在线播放 1080p 全功能演示视频">
    <img src="docs/video-poster.jpg" width="760" alt="Butch Link v1.2.1 全功能使用演示视频封面" />
  </a>
  <br/>
  <sub>👉 <a href="https://butchcating.github.io/butch-link/#video"><strong>点击前往官网在线播放（支持 12 章节一键跳转）</strong></a> &nbsp;|&nbsp; <a href="https://butchcating.github.io/butch-link/tutorial.mp4">直接打开 MP4 视频</a></sub>
</p>

## ✨ 简介

**Butch Link** 是一款基于纯标准 OpenSSH 协议（RFC 4254 `direct-tcpip`）构建的轻量级跨平台桌面规则路由工具。  
无需在服务器上安装任何第三方服务端程序或开放额外端口，仅借助自有服务器自带的 `sshd`，即可为 **Antigravity、Claude、ChatGPT、Codex** 等 AI 编程与效率工具以及多云/内网开发调试提供稳定、可控的本地专属链路。

## 🚀 核心特性

- **服务端零改动**：100% 标准 SSH-2.0 协议通信，零额外进程、零新增暴露端口，符合云厂商常规运维规范。
- **多节点管理与实时延迟**：支持添加、编辑、删除与一键切换多台 SSH 节点，实时检测当前网络延迟，列表自动对 IP 后两段脱敏（`x.x.*.*`）。
- **统一密钥与三种部署方式**：本机仅生成一对 `butch-link` 专属 Ed25519 密钥，添加服务器支持「密码一键部署 / 复制命令手动部署 / 已部署直加」。
- **可视化规则路由与泛解析**：每条规则支持自定义名称、单条启用/停用与编辑，支持 `*.example.com` 等泛解析通配符，按列表从上到下优先匹配，可将特定域名精准指定到某台服务器或本机直连。
- **双模式严格互斥**：
  - **系统代理（推荐）**：连接自动接管、断开与异常退出自动还原，内置一键清理系统代理与 DNS 缓存。
  - **应用注入**：不修改系统代理，自动扫描本机已安装应用，支持单个或一键批量为多个指定应用注入独立代理。
- **AES-256-GCM 加密迁移**：一键加密导出/导入全部节点、统一密钥与规则（`.butch` 备份文件），在 macOS 与 Windows 间安全同步。
- **原生轻量体验**：自动跟随系统浅色/深色主题；打开窗口正常显示于 Dock，关闭窗口自动隐藏至顶部状态栏后台运行；休眠/切网秒级重连；内置本地 API 防跨站（CSRF）保护。

---

## 📖 使用方法

### 1. 下载与启动
- **macOS (Apple Silicon)**：前往本仓库 `Releases` 下载 `Butch Link.app`，拖入「应用程序」文件夹后双击打开。
  > 如首次打开提示“无法验证开发者”，请在「系统设置 → 隐私与安全性」中点击“仍要打开”，或在终端执行 `xattr -cr "/Applications/Butch Link.app"`。
- **Windows (64位)**：下载 `ButchLink.exe`，放到任意目录双击运行即可（绿色单文件，无需安装）。
- **Android (8.0+)**：前往 `Releases` 下载 `Butch-Link-v*-Android.apk` 直接安装。内置 Go 核心引擎与原生 `VpnService`，支持从电脑端导出的 `.butch` 加密备份一键导入全部节点与规则。
- **iOS (15.0+)**：前往 `Releases` 下载未签名 `.ipa`（适用于 TrollStore / 个人签名）或完整 `XcodeProject.zip`（含 `NEPacketTunnelProvider` 网络扩展，用 Xcode 绑定 Apple Developer 账号签名安装到真机）。

### 2. 三种运行模式（概览页一键切换）
Butch Link 将代理范围与分流策略合并为清晰的 **三选一运行模式**：
- **规则分流（推荐）**：整机生效（含 Safari、原生 App 与所有软件），按左侧 **「规则」** 页放通 AI/GitHub 等外网，国内网站与常规流量走本机直连；断开或退出时自动还原系统代理。
- **全局代理**：整机生效，除 `localhost` 与局域网外，**所有公网流量 100% 走当前默认节点**，左侧「规则」页自动隐藏。
- **仅指定应用（与 Clash 零冲突）**：不修改系统代理。在「概览」页添加应用后点击 **「注入启动」** 或 **「一键注入全部」**，仅让所选应用（适用于 Antigravity / Cursor / Chrome 等 Electron/Chromium/终端工具）走默认节点（如需在应用内按规则分流，可勾选卡片右上角「应用内启用规则」）。Safari 与 Apple 原生 App（如原生 `Gemini.app`）请使用「规则分流」或「全局代理」。

### 3. 添加服务器节点（三种方式任选）
切换到左侧 **「节点」** 页面，点击右上角 **「+ 添加节点」**，填写节点名称、服务器 IP、SSH 端口（默认 `22`）和用户名（默认 `root`）：
1. **一键部署（最省事）**：输入服务器登录密码，软件仅登录一次，自动将本机统一的 `butch-link` 公钥写入服务器 `~/.ssh/authorized_keys`（**不保存密码，不安装任何额外软件**）。
2. **手动复制命令**：一键复制弹窗里的公钥写入命令，在云厂商控制台（如 Workbench）或终端粘贴执行后，点击「我已执行，确认添加」。
3. **已部署直加**：如果该服务器之前已写入过本机 `butch-link` 公钥，直接点击添加即可。

### 4. 分流模式（智能规则 vs 全局）
**「工作方式（系统代理 / 应用注入）」**与**「分流模式（智能规则 / 全局）」**相互独立，可自由组合：

- **智能规则模式（默认，推荐）**：
  - 左侧 **「规则」** 页面生效（所有规则实时热生效，无需重连）：
  - **常见服务**：直接点击开关即可放通或关闭（如 Google AI / Antigravity、GitHub、OpenAI / ChatGPT、Claude、国内 `.cn` 直连等）。
  - **自定义规则**：输入规则名称、域名或泛解析（如 `*.openai.com`、`*.google.*`、`*claude*`），动作可选「走当前默认节点」「本机直连」或「指定 → 某台特定服务器」。
  - 规则按列表**从上到下**优先匹配，每条规则均可随时「停用 / 启用」「编辑」或「删除」。
- **全局模式**：
  - 除 `localhost` 和局域网地址外，**所有进入 Butch Link 的公网流量 100% 直接走当前默认节点**，所有分流规则暂停生效，左侧 **「规则」** 入口会自动隐藏（切回「智能规则」后立即恢复）。
  - 实用组合：**「应用注入 + 全局」** 可让被注入的单个或多个指定应用 100% 走默认节点，同时本机其他未注入应用完全不受影响。

### 5. 开始连接与后台常驻
- 回到 **「概览」** 页，选择默认节点，点击 **「连接链路」** 即可开始使用（支持点击 **「放通测速」** 实测各放通规则的真实延迟）。
- 点击窗口左上角关闭按钮不会断开连接，软件会自动收进 **macOS 顶部状态栏 / Windows 右下角托盘** 后台常驻，小图标菜单可实时查看当前节点、命中规则与延迟。

### 6. 多设备加密迁移（Mac ↔ Windows）
- 在 **「节点」** 页点击 **「导出」**，设置一个加密密码即可生成 AES-256-GCM 加密的 `.butch` 备份文件（内含全部服务器、统一 `butch-link` 密钥及分流规则）。
- 在另一台电脑打开 Butch Link，点击 **「导入」**，选择 `.butch` 文件并输入密码即可一键还原，无需重新部署服务器。

### 7. 常见问题
- **切换其他代理软件后无法上网？**：在 **「节点 → 更多设置」** 中点击 **「一键清理系统代理与 DNS 缓存」**，可一键清除残留的系统代理 / PAC 配置并刷新系统 DNS 缓存。
- **修改本地监听端口**：在 **「节点 → 更多设置」** 修改 HTTP / SOCKS5 本地端口并保存，如当前已连接会自动平滑重启监听。

---

## 🏗️ 架构简图

```text
[ 本机应用 / 系统代理 ]
          │  (仅监听 127.0.0.1:10809 HTTP / 10808 SOCKS5)
          ▼
   ┌──────────────┐
   │  Butch Link  │  ← 本地规则引擎（泛解析 / 按序匹配 / 指定节点）
   └──────┬───────┘
          ├── 命中直连规则 ──▶ 本机直连
          ├── 命中默认规则 ──▶ 标准 SSH-2.0 ──▶ [ 默认节点 sshd ]
          └── 命中指定规则 ──▶ 标准 SSH-2.0 ──▶ [ 指定节点 sshd ]
```

## 🛠️ 从源码构建

需要 Go 1.23+ 环境：

```bash
# 运行单元测试
go test ./...

# 编译 macOS (Apple Silicon)
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o butch-link .

# 交叉编译 Windows (64-bit, 无黑框)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H windowsgui" -o ButchLink.exe .
```

## 🤝 社区致谢

本项目认可并支持 [LINUX DO 社区](https://linux.do/) 的开源分享精神，感谢社区为开发者提供真诚、友善的技术交流平台。

## ⚠️ 免责声明

本项目基于标准 SSH 协议构建，仅用于合法的服务器运维、远程开发与个人开发接口调试，不提供任何服务器节点。请使用者严格遵守所在国家/地区的法律法规以及所使用云服务商的服务条款。
