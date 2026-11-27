package bundle

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"antigravity-link/internal/config"
	"golang.org/x/crypto/scrypt"
)

const FormatVersion = "butch-link-bundle-v1"

type Payload struct {
	Servers         []config.ServerNode `json:"servers"`
	ButchPrivateKey string              `json:"butch_private_key,omitempty"`
	HostRoutes      []config.HostRoute  `json:"host_routes,omitempty"`
	EnabledPresets  []string            `json:"enabled_presets,omitempty"`
	NamedRules      []config.NamedRule  `json:"named_rules,omitempty"`
}

type Envelope struct {
	Format     string `json:"format"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func deriveKey(password string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(password), salt, 32768, 8, 1, 32)
}

func Encrypt(payload Payload, password string) ([]byte, error) {
	if len(password) < 4 {
		return nil, errors.New("加密密码至少需要 4 位字符")
	}
	plain, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	key, err := deriveKey(password, salt)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, []byte(FormatVersion))

	env := Envelope{
		Format:     FormatVersion,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	}
	return json.MarshalIndent(env, "", "  ")
}

func Decrypt(data []byte, password string) (Payload, error) {
	var payload Payload
	if password == "" {
		return payload, errors.New("请输入解密密码")
	}
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return payload, errors.New("导入文件格式无效（不是有效的 Butch 加密配置）")
	}
	if env.Format != FormatVersion {
		return payload, fmt.Errorf("不支持的配置文件版本: %s", env.Format)
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil {
		return payload, errors.New("文件数据损坏 (salt)")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return payload, errors.New("文件数据损坏 (nonce)")
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return payload, errors.New("文件数据损坏 (ciphertext)")
	}

	key, err := deriveKey(password, salt)
	if err != nil {
		return payload, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return payload, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return payload, err
	}
	plain, err := gcm.Open(nil, nonce, ct, []byte(FormatVersion))
	if err != nil {
		return payload, errors.New("解密失败：密码错误或文件已被篡改")
	}
	if err := json.Unmarshal(plain, &payload); err != nil {
		return payload, errors.New("配置内容解析失败")
	}
	return payload, nil
}

// ExportFromConfig builds an encrypted bundle from the current config and unified Butch key.
func ExportFromConfig(cfg config.Config, password string) ([]byte, error) {
	privPath, _, err := config.EnsureButchKey()
	if err != nil {
		return nil, err
	}
	privBytes, _ := os.ReadFile(privPath)

	payload := Payload{
		Servers:         cfg.Servers,
		ButchPrivateKey: string(privBytes),
		HostRoutes:      cfg.HostRoutes,
		EnabledPresets:  cfg.EnabledPresets,
		NamedRules:      cfg.NamedRules,
	}
	return Encrypt(payload, password)
}
