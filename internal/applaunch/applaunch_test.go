package applaunch

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveExecutableSkipsCrashpadHandler(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin-only .app bundle test")
	}
	appDir := filepath.Join(t.TempDir(), "Muse.app")
	macOSDir := filepath.Join(appDir, "Contents", "MacOS")
	if err := os.MkdirAll(macOSDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Simulate Muse.app: binary/missing CFBundleExecutable + alphabetical EndoCrashpadHandler before Muse
	_ = os.WriteFile(filepath.Join(appDir, "Contents", "Info.plist"), []byte("bplist00"), 0644)
	_ = os.WriteFile(filepath.Join(macOSDir, "EndoCrashpadHandler"), []byte("small"), 0755)
	_ = os.WriteFile(filepath.Join(macOSDir, "Muse"), []byte("main-app-binary-content"), 0755)

	got, err := ResolveExecutable(appDir)
	if err != nil {
		t.Fatalf("ResolveExecutable failed: %v", err)
	}
	want := filepath.Join(macOSDir, "Muse")
	if got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
}
