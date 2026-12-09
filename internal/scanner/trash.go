package scanner

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// TrashSize returns the total size in bytes of ~/.Trash, or 0 if empty/unreadable.
func TrashSize() uint64 {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return 0
	}
	return trashDirSize(filepath.Join(homeDir, ".Trash"))
}

func trashDirSize(trashDir string) uint64 {
	entries, err := os.ReadDir(trashDir)
	if err != nil || len(entries) == 0 {
		return 0
	}
	output, err := exec.Command("du", "-sk", trashDir).Output()
	if err != nil {
		log.Printf("du -sk %s returned error (using partial output): %v", trashDir, err)
	}
	for line := range strings.SplitSeq(string(output), "\n") {
		if sizeBytes, _, ok := parseDuLine(line); ok {
			return sizeBytes
		}
	}
	return 0
}

// EmptyTrash permanently deletes all entries inside ~/.Trash.
// Returns counts of removed and failed entries, plus an error if ~/.Trash cannot be read.
func EmptyTrash() (removed int, failed int, err error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return 0, 0, fmt.Errorf("failed to locate home directory: %w", err)
	}
	return emptyTrashDir(filepath.Join(homeDir, ".Trash"))
}

func emptyTrashDir(trashDir string) (removed int, failed int, err error) {
	entries, err := os.ReadDir(trashDir)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to read %s: %w", trashDir, err)
	}
	for _, entry := range entries {
		p := filepath.Join(trashDir, entry.Name())
		if rmErr := os.RemoveAll(p); rmErr != nil {
			log.Printf("failed to remove trash entry %s: %v", p, rmErr)
			failed++
			continue
		}
		removed++
	}
	return removed, failed, nil
}

// MoveToTrash moves a file or directory to the macOS Trash using /usr/bin/trash.
func MoveToTrash(path string) error {
	cleanPath := filepath.Clean(path)
	var stderr bytes.Buffer
	cmd := exec.Command("/usr/bin/trash", cleanPath)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("trash %s: %s (%w)", cleanPath, msg, err)
		}
		return fmt.Errorf("trash %s: %w", cleanPath, err)
	}
	return nil
}
