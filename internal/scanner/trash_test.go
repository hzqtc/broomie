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
