package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrashDirSizeAndEmptyTrashDir(t *testing.T) {
	trashDir := filepath.Join(t.TempDir(), ".Trash")
	if err := os.MkdirAll(trashDir, 0700); err != nil {
		t.Fatal(err)
	}
	if got := trashDirSize(trashDir); got != 0 {
		t.Fatalf("expected 0 for empty trash dir, got %d", got)
	}

	if err := os.WriteFile(filepath.Join(trashDir, "a.bin"), make([]byte, 8192), 0644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(trashDir, "dir")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.bin"), make([]byte, 8192), 0644); err != nil {
		t.Fatal(err)
	}

	if got := trashDirSize(trashDir); got < 8192 {
		t.Fatalf("expected trashDirSize >= 8192, got %d", got)
	}

	removed, failed, err := emptyTrashDir(trashDir)
	if err != nil || failed != 0 || removed != 2 {
		t.Fatalf("emptyTrashDir() = (%d, %d, %v), want (2, 0, nil)", removed, failed, err)
	}
	if _, err := os.Stat(trashDir); err != nil {
		t.Fatalf("expected trashDir itself to still exist: %v", err)
	}
	if got := trashDirSize(trashDir); got != 0 {
		t.Fatalf("expected 0 after emptying trash, got %d", got)
	}
}
