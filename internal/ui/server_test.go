package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"antigravity-link/internal/config"
	"antigravity-link/internal/tunnel"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	config.SetCustomDir(t.TempDir())
	cfg := config.Default()
	cfg.ProxyModeChosen = true
	_ = config.Save(cfg)
	mgr := tunnel.NewManager(cfg)
	return NewServer(mgr, func() {}, func() {}).Handler()
}

func TestCSRFGuardBlocksExternalHostAndOrigin(t *testing.T) {
	h := newTestHandler(t)

	// Evil Host header must be rejected with 403
	req := httptest.NewRequest(http.MethodGet, "http://evil.com/api/status", nil)
	req.Host = "evil.com"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for evil Host, got %d", rec.Code)
	}

	// Evil Origin on POST must be rejected with 403
	req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18088/api/config", bytes.NewBufferString(`{}`))
	req2.Host = "127.0.0.1:18088"
	req2.Header.Set("Origin", "https://attacker.example")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for evil Origin, got %d", rec2.Code)
	}

	// Legitimate local Host must succeed
	req3 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18088/api/status", nil)
	req3.Host = "127.0.0.1:18088"
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for local Host, got %d", rec3.Code)
	}
}

func TestAppsAllowedWithSystemProxyEnabled(t *testing.T) {
	h := newTestHandler(t)

	body := `{"name":"Antigravity","path":"/Applications/Antigravity.app","auto_launch":true}`
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18088/api/apps/add", bytes.NewBufferString(body))
	req.Host = "127.0.0.1:18088"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 adding app while system proxy enabled, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		OK     bool          `json:"ok"`
		Config config.Config `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(resp.Config.TargetApps) != 1 || resp.Config.TargetApps[0].Name != "Antigravity" {
		t.Fatalf("expected Antigravity in TargetApps, got %+v", resp.Config.TargetApps)
	}
}

func TestEncryptedExportImportRoundtripAPI(t *testing.T) {
	h := newTestHandler(t)

	// Export with password
	expReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18088/api/export", bytes.NewBufferString(`{"password":"test-pass-123"}`))
	expReq.Host = "127.0.0.1:18088"
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", expRec.Code, expRec.Body.String())
	}
	var expResp struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(expRec.Body.Bytes(), &expResp); err != nil || expResp.Content == "" {
		t.Fatalf("unexpected export payload: %s", expRec.Body.String())
	}

	// Import with wrong password must fail with 400
	badBody, _ := json.Marshal(map[string]string{"content": expResp.Content, "password": "wrong-password"})
	badReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18088/api/import", bytes.NewReader(badBody))
	badReq.Host = "127.0.0.1:18088"
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code == http.StatusOK {
		t.Fatalf("expected import with wrong password to fail, got 200")
	}

	// Import with correct password must succeed
	okBody, _ := json.Marshal(map[string]string{"content": expResp.Content, "password": "test-pass-123"})
	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18088/api/import", bytes.NewReader(okBody))
	okReq.Host = "127.0.0.1:18088"
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("import with valid password failed: %d %s", okRec.Code, okRec.Body.String())
	}
}
