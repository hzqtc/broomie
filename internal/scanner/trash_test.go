package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveToTrashDir(t *testing.T) {
	root := t.TempDir()
	trashDir := filepath.Join(root, ".Trash")

	f1 := filepath.Join(root, "report.log")
	if err := os.WriteFile(f1, []byte("first"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := moveToTrashDir(f1, trashDir); err != nil {
		t.Fatalf("first moveToTrashDir failed: %v", err)
	}
	if _, err := os.Stat(f1); !os.IsNotExist(err) {
		t.Fatalf("expected original file to be moved")
	}
	if _, err := os.Stat(filepath.Join(trashDir, "report.log")); err != nil {
		t.Fatalf("expected file in trash dir: %v", err)
	}

	// Second file with same name should get collision-safe suffix
	f2 := filepath.Join(root, "report.log")
	if err := os.WriteFile(f2, []byte("second"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := moveToTrashDir(f2, trashDir); err != nil {
		t.Fatalf("second moveToTrashDir failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(trashDir, "report 2.log")); err != nil {
		t.Fatalf("expected collision-safe file 'report 2.log' in trash dir: %v", err)
	}
}

func TestIsInsideDir(t *testing.T) {
	if !isInsideDir("/Users/me/.Trash/foo", "/Users/me/.Trash") {
		t.Fatal("expected /Users/me/.Trash/foo to be inside /Users/me/.Trash")
	}
	if isInsideDir("/Users/me/.Trash", "/Users/me/.Trash") {
		t.Fatal("expected trash dir itself not to be reported as inside")
	}
	if isInsideDir("/Users/me/Downloads/foo", "/Users/me/.Trash") {
		t.Fatal("expected /Users/me/Downloads/foo not to be inside /Users/me/.Trash")
	}
}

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
