package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
)

const ButchKeyComment = "butch-link"

func ButchPrivateKeyPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "butch_ed25519"), nil
}

func ButchPublicKeyPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "butch_ed25519.pub"), nil
}

// EnsureButchKey guarantees a single unified Ed25519 key pair labeled "butch-link"
// exists in ~/.antigravity-link/butch_ed25519(.pub) and returns (privPath, pubKeyLine).
func EnsureButchKey() (string, string, error) {
	privPath, err := ButchPrivateKeyPath()
	if err != nil {
		return "", "", err
	}
	pubPath, err := ButchPublicKeyPath()
	if err != nil {
		return "", "", err
	}

	// Reuse existing key pair if already present
	if privBytes, err := os.ReadFile(privPath); err == nil {
		signer, parseErr := ssh.ParsePrivateKey(privBytes)
		if parseErr == nil {
			pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " " + ButchKeyComment
			_ = os.WriteFile(pubPath, []byte(pubLine+"\n"), 0644)
			return privPath, pubLine, nil
		}
	}

	// Generate once
	pubKey, privKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("生成 Butch 密钥失败: %w", err)
	}
	sshPub, err := ssh.NewPublicKey(pubKey)
	if err != nil {
		return "", "", fmt.Errorf("转换 Butch 公钥失败: %w", err)
	}
	pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " " + ButchKeyComment

	pemBlock, err := ssh.MarshalPrivateKey(privKey, ButchKeyComment)
	if err != nil {
		return "", "", fmt.Errorf("封装 Butch 私钥失败: %w", err)
	}
	privBytes := pem.EncodeToMemory(pemBlock)

	if err := os.WriteFile(privPath, privBytes, 0600); err != nil {
		return "", "", fmt.Errorf("保存 Butch 私钥失败: %w", err)
	}
	if err := os.WriteFile(pubPath, []byte(pubLine+"\n"), 0644); err != nil {
		return "", "", fmt.Errorf("保存 Butch 公钥失败: %w", err)
	}
	return privPath, pubLine, nil
}

// InstallButchPrivateKey writes an imported Butch private key and regenerates its .pub file.
func InstallButchPrivateKey(privPEM string) (string, error) {
	trimmed := strings.TrimSpace(privPEM) + "\n"
	signer, err := ssh.ParsePrivateKey([]byte(trimmed))
	if err != nil {
		return "", fmt.Errorf("导入的私钥无效: %w", err)
	}
	privPath, err := ButchPrivateKeyPath()
	if err != nil {
		return "", err
	}
	pubPath, err := ButchPublicKeyPath()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(privPath, []byte(trimmed), 0600); err != nil {
		return "", err
	}
	pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " " + ButchKeyComment
	_ = os.WriteFile(pubPath, []byte(pubLine+"\n"), 0644)
	return privPath, nil
}

func ManualDeployCommand(pubLine string) string {
	return fmt.Sprintf(
		`mkdir -p ~/.ssh && chmod 700 ~/.ssh && touch ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && (grep -qxF '%s' ~/.ssh/authorized_keys || echo '%s' >> ~/.ssh/authorized_keys)`,
		pubLine, pubLine,
	)
}
