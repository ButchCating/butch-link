package bundle

import (
	"testing"

	"antigravity-link/internal/config"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	orig := Payload{
		Servers: []config.ServerNode{
			{ID: "srv-1", Name: "节点 A", Host: "203.0.113.10", Port: 22, Username: "root"},
			{ID: "srv-2", Name: "日本东京", Host: "1.2.3.4", Port: 2222, Username: "ubuntu"},
		},
		ButchPrivateKey: "-----BEGIN OPENSSH PRIVATE KEY-----\nTESTKEY\n-----END OPENSSH PRIVATE KEY-----\n",
		HostRoutes: []config.HostRoute{
			{Name: "OpenAI 专属", Pattern: "*.openai.com", Match: "WILDCARD", ServerID: "srv-2"},
		},
		EnabledPresets: []string{"antigravity", "github"},
		NamedRules: []config.NamedRule{
			{Name: "Vercel 站", Match: "WILDCARD", Pattern: "*.vercel.com", Action: "PROXY"},
		},
	}

	enc, err := Encrypt(orig, "my-secret-pass")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Wrong password must fail
	if _, err := Decrypt(enc, "wrong-pass"); err == nil {
		t.Fatalf("expected Decrypt with wrong password to fail")
	}

	// Correct password must restore everything accurately
	dec, err := Decrypt(enc, "my-secret-pass")
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if len(dec.Servers) != 2 || dec.Servers[1].Name != "日本东京" || dec.ButchPrivateKey != orig.ButchPrivateKey {
		t.Fatalf("decrypted payload mismatch: %+v", dec)
	}
	if len(dec.HostRoutes) != 1 || dec.HostRoutes[0].Pattern != "*.openai.com" {
		t.Fatalf("host routes mismatch: %+v", dec.HostRoutes)
	}
}
