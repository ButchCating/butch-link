package deploy

import (
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"antigravity-link/internal/config"
	"golang.org/x/crypto/ssh"
)

type Request struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type Result struct {
	OK      bool     `json:"ok"`
	KeyPath string   `json:"key_path"`
	Steps   []string `json:"steps"`
	Error   string   `json:"error,omitempty"`
}

// AutoDeploy connects with username+password once, reuses the single unified Butch Ed25519 key pair,
// installs the public key into ~/.ssh/authorized_keys, verifies connectivity, and never stores the password.
func AutoDeploy(req Request) Result {
	res := Result{Steps: make([]string, 0, 8)}
	addStep := func(s string) { res.Steps = append(res.Steps, s) }

	host := strings.TrimSpace(req.Host)
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = "root"
	}
	port := req.Port
	if port <= 0 {
		port = 22
	}
	if host == "" || req.Password == "" {
		res.Error = "请填写服务器 IP 和登录密码"
		return res
	}

	// 1. Ensure single unified Butch key pair exists
	keyPath, pubLine, err := config.EnsureButchKey()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	addStep("已就绪本机统一 Butch 密钥对 (butch-link)")

	// 2. Connect via password once
	addStep(fmt.Sprintf("正在使用账号 %s 连接 %s:%d ...", user, host, port))
	sshCfg := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(req.Password),
			ssh.KeyboardInteractive(func(u, instruction string, questions []string, echos []bool) ([]string, error) {
				ans := make([]string, len(questions))
				for i := range questions {
					ans[i] = req.Password
				}
				return ans, nil
			}),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         15 * time.Second,
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	client, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		res.Error = fmt.Sprintf("SSH 登录失败（请检查 IP/端口/账号密码及安全组）: %v", err)
		return res
	}
	defer client.Close()
	addStep("SSH 账号密码认证成功")

	// 3. Install unified Butch public key into remote ~/.ssh/authorized_keys
	installCmd := config.ManualDeployCommand(pubLine)
	if out, err := runRemote(client, installCmd); err != nil {
		res.Error = fmt.Sprintf("写入服务器公钥失败: %v (%s)", err, strings.TrimSpace(out))
		return res
	}
	addStep("已将 Butch 公钥写入服务器 ~/.ssh/authorized_keys（服务端未安装任何额外软件）")

	// 4. Verify reachability from server
	checkCmd := `curl -I -s --max-time 6 https://antigravity.google | head -n 1`
	if out, err := runRemote(client, checkCmd); err == nil && strings.Contains(out, "200") {
		addStep("节点网络检测通过：" + strings.TrimSpace(out))
	} else {
		addStep("公钥已部署完成（节点访问测试返回: " + strings.TrimSpace(out) + "）")
	}

	res.OK = true
	res.KeyPath = keyPath
	return res
}

func runRemote(client *ssh.Client, cmd string) (string, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	err = sess.Run(cmd)
	return buf.String(), err
}
