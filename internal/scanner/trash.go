package scanner

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// MoveToTrash moves a file or directory to the macOS Trash.
// It uses the built-in macOS `trash` utility when available, falling back to
// renaming into ~/.Trash with collision-safe naming.
func MoveToTrash(path string) error {
	cleanPath := filepath.Clean(path)
	if homeDir, err := os.UserHomeDir(); err == nil {
		trashDir := filepath.Join(homeDir, ".Trash")
		if isInsideDir(cleanPath, trashDir) {
			return fmt.Errorf("path is already in Trash: %s", cleanPath)
		}
	}

	if trashBin, err := exec.LookPath("trash"); err == nil {
		var stderr bytes.Buffer
		cmd := exec.Command(trashBin, cleanPath)
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("trash %s: %s (%w)", cleanPath, msg, err)
			}
			return fmt.Errorf("trash %s: %w", cleanPath, err)
		}
		return nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to locate home directory: %w", err)
	}
	return moveToTrashDir(cleanPath, filepath.Join(homeDir, ".Trash"))
}

func isInsideDir(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func moveToTrashDir(path, trashDir string) error {
	if err := os.MkdirAll(trashDir, 0700); err != nil {
		return fmt.Errorf("failed to access trash dir: %w", err)
	}
	dest := uniqueTrashDest(trashDir, filepath.Base(path))
	if err := os.Rename(path, dest); err != nil {
		return fmt.Errorf("failed to move %s to %s: %w", path, dest, err)
	}
	return nil
}

func uniqueTrashDest(trashDir, base string) string {
	dest := filepath.Join(trashDir, base)
	if _, err := os.Lstat(dest); os.IsNotExist(err) {
		return dest
	}
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	for i := 2; ; i++ {
		candidate := filepath.Join(trashDir, fmt.Sprintf("%s %d%s", name, i, ext))
		if _, err := os.Lstat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}
