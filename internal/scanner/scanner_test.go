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
		{"standard line", "1024\t/Users/test/Library/Caches/foo", 1024 * 1024, "/Users/test/Library/Caches/foo", true},
		{"path with spaces", "42\t/Users/test/Library/Application Support/Google Chrome/Cache", 42 * 1024, "/Users/test/Library/Application Support/Google Chrome/Cache", true},
		{"empty line", "", 0, "", false},
		{"invalid size", "abc\t/tmp/foo", 0, "", false},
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
	<key>CFBundleIdentifier</key>
	<string>com.microsoft.VSCode</string>
</dict>
</plist>`
	if err := os.WriteFile(plistPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	if got := readBundleIdentifier(plistPath); got != "com.microsoft.VSCode" {
		t.Fatalf("readBundleIdentifier() = %q, want com.microsoft.VSCode", got)
	}
}

func TestIsDeletedBundle(t *testing.T) {
	installed := map[string]struct{}{
		"com.google.chrome":    {},
		"com.microsoft.vscode": {},
	}

	notDeleted := []string{
		"com.google.Chrome",
		"com.google.Chrome.savedState",
		"com.microsoft.VSCode.helper",
		"Google", // non-reverse-DNS entries are ignored
	}
	for _, entry := range notDeleted {
		if isDeletedBundle(entry, installed) {
			t.Errorf("expected %q NOT to be flagged as deleted bundle", entry)
		}
	}

	deleted := []string{
		"com.google.GoogleEarthPro",
		"com.deleted.OldApp",
		"com.deleted.OldApp.savedState",
	}
	for _, entry := range deleted {
		if !isDeletedBundle(entry, installed) {
			t.Errorf("expected %q to be flagged as deleted bundle", entry)
		}
	}
}

func TestTargetPathScannerAndSymlinkSkip(t *testing.T) {
	root := t.TempDir()
	appCache := filepath.Join(root, "MyApp", "Cache")
	if err := os.MkdirAll(appCache, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appCache, "blob"), make([]byte, 8192), 0644); err != nil {
		t.Fatal(err)
	}

	symlinkCache := filepath.Join(root, "LinkedApp", "Cache")
	if err := os.MkdirAll(filepath.Dir(symlinkCache), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(appCache, symlinkCache); err != nil {
		t.Fatal(err)
	}

	s := &pathScanner{
		globTargets: true,
		paths:       []string{filepath.Join(root, "*", "Cache")},
		filters:     []filter{sizeFilter(1024)},
		reason:      AppCache,
	}
	results := s.scan()
	if len(results) != 1 || results[0].Path != appCache || results[0].Size < 4096 {
		t.Fatalf("unexpected scan results: %+v", results)
	}
}
