package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseDuLine(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		wantSize uint64
		wantPath string
		wantOK   bool
	}{
		{
			name:     "standard line",
			line:     "1024\t/Users/test/Library/Caches/foo",
			wantSize: 1024 * 1024,
			wantPath: "/Users/test/Library/Caches/foo",
			wantOK:   true,
		},
		{
			name:     "path with spaces",
			line:     "42\t/Users/test/Library/Application Support/Google Chrome/Cache",
			wantSize: 42 * 1024,
			wantPath: "/Users/test/Library/Application Support/Google Chrome/Cache",
			wantOK:   true,
		},
		{
			name:   "empty line",
			line:   "",
			wantOK: false,
		},
		{
			name:   "invalid size",
			line:   "abc\t/tmp/foo",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			size, path, ok := parseDuLine(tc.line)
			if ok != tc.wantOK || size != tc.wantSize || path != tc.wantPath {
				t.Fatalf("parseDuLine(%q) = (%d, %q, %v), want (%d, %q, %v)",
					tc.line, size, path, ok, tc.wantSize, tc.wantPath, tc.wantOK)
			}
		})
	}
}

func TestContainerPrefixExclusionFilter(t *testing.T) {
	f := containerPrefixExclusionFilter("com.apple.")

	if f(&ScanResult{Path: "/Users/me/Library/Containers/com.apple.Safari/Data/Library/Caches"}) {
		t.Fatal("expected com.apple.Safari container cache to be excluded")
	}
	if f(&ScanResult{Path: "/Users/me/Library/Group Containers/com.apple.notes/Library/Caches"}) {
		t.Fatal("expected com.apple.notes group container cache to be excluded")
	}
	if !f(&ScanResult{Path: "/Users/me/Library/Containers/com.example.App/Data/Library/Caches"}) {
		t.Fatal("expected third-party container cache to be included")
	}
	if !f(&ScanResult{Path: "/Users/me/Library/Application Support/Slack/Cache"}) {
		t.Fatal("expected Electron app cache to be included")
	}
}

func TestExtensionFilter(t *testing.T) {
	f := extensionFilter(".dmg", ".pkg")

	if !f(&ScanResult{Path: "/Users/me/Downloads/App.dmg"}) {
		t.Fatal("expected .dmg to match")
	}
	if !f(&ScanResult{Path: "/Users/me/Downloads/Installer.PKG"}) {
		t.Fatal("expected case-insensitive .PKG to match")
	}
	if f(&ScanResult{Path: "/Users/me/Downloads/archive.zip"}) {
		t.Fatal("expected .zip not to match")
	}
}

func TestReadBundleIdentifier(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")
	content := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>Visual Studio Code</string>
	<key>CFBundleIdentifier</key>
	<string>com.microsoft.VSCode</string>
</dict>
</plist>`
	if err := os.WriteFile(plistPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	got := readBundleIdentifier(plistPath)
	if got != "com.microsoft.VSCode" {
		t.Fatalf("readBundleIdentifier() = %q, want %q", got, "com.microsoft.VSCode")
	}
}

func TestTargetPathScannerAndSymlinkSkip(t *testing.T) {
	root := t.TempDir()
	appCache := filepath.Join(root, "MyApp", "Cache")
	if err := os.MkdirAll(appCache, 0755); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 8192)
	if err := os.WriteFile(filepath.Join(appCache, "blob"), data, 0644); err != nil {
		t.Fatal(err)
	}

	// Create a symlink that should be skipped by targetPathScanner
	symlinkCache := filepath.Join(root, "LinkedApp", "Cache")
	if err := os.MkdirAll(filepath.Dir(symlinkCache), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(appCache, symlinkCache); err != nil {
		t.Fatal(err)
	}

	s := &targetPathScanner{
		patterns: []string{filepath.Join(root, "*", "Cache")},
		filters:  []filter{sizeFilter(1024)},
		reason:   AppCache,
	}
	results := s.scan()
	if len(results) != 1 {
		t.Fatalf("expected 1 result (skipping symlink), got %d: %+v", len(results), results)
	}
	if results[0].Path != appCache {
		t.Fatalf("expected path %q, got %q", appCache, results[0].Path)
	}
	if results[0].Size < 4096 {
		t.Fatalf("expected size >= 4096, got %d", results[0].Size)
	}
}
