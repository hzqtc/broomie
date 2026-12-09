package model

import (
	"broomie/internal/scanner"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCtrlCQuitsDuringLoading(t *testing.T) {
	m := InitialModel()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected tea.Quit cmd on ctrl+c")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}
}

func TestKeysIgnoredDuringLoading(t *testing.T) {
	m := InitialModel()
	// Pressing 'X' while still loading should not quit or produce output.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'X'}})
	if cmd != nil {
		t.Fatalf("expected nil cmd when pressing X during loading, got %v", cmd)
	}
	if nextModel := next.(Model); len(nextModel.Output) != 0 {
		t.Fatalf("expected empty output during loading, got %v", nextModel.Output)
	}
}

func TestTrashConfirmationCancel(t *testing.T) {
	m := InitialModel()
	var trashed []string
	m.trashFunc = func(p string) error {
		trashed = append(trashed, p)
		return nil
	}

	next, _ := m.Update(scanCompleteMsg{results: []*scanner.ScanResult{
		{Path: "/tmp/a", Size: 2048, Selected: true},
	}})
	m = next.(Model)

	// Press 'd' to enter confirmation
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if !m.confirmingTrash {
		t.Fatal("expected confirmingTrash to be true after pressing d")
	}
	if !strings.Contains(m.selection.View(), "Move") {
		t.Fatalf("expected confirmation prompt in info panel, got %q", m.selection.View())
	}

	// Cancel with 'n'
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = next.(Model)
	if m.confirmingTrash {
		t.Fatal("expected confirmingTrash to be false after pressing n")
	}
	if cmd != nil {
		t.Fatalf("expected nil cmd on cancel, got %v", cmd)
	}
	if len(trashed) != 0 {
		t.Fatalf("expected nothing to be trashed on cancel, got %v", trashed)
	}
}

func TestTrashConfirmationExecuteAndPartialFailure(t *testing.T) {
	m := InitialModel()
	m.trashFunc = func(p string) error {
		if p == "/tmp/fail" {
			return errors.New("permission denied")
		}
		return nil
	}

	next, _ := m.Update(scanCompleteMsg{results: []*scanner.ScanResult{
		{Path: "/tmp/ok", Size: 4096, Selected: true},
		{Path: "/tmp/fail", Size: 2048, Selected: true},
	}})
	m = next.(Model)

	// Press 'd' then 'y'
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	if !m.trashing {
		t.Fatal("expected trashing to be true after confirming")
	}
	if cmd == nil {
		t.Fatal("expected trash cmd after confirming")
	}

	// Run the async command and feed its result back to Update
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(Model)
	if m.trashing {
		t.Fatal("expected trashing to be false after trashCompleteMsg")
	}

	// Only /tmp/fail should remain selected in the table
	remaining := m.table.SelectedResults()
	if len(remaining) != 1 || remaining[0].Path != "/tmp/fail" {
		t.Fatalf("expected only /tmp/fail to remain, got %+v", remaining)
	}
	if !strings.Contains(m.selection.View(), "1 failed") {
		t.Fatalf("expected failure summary in info panel, got %q", m.selection.View())
	}
}

func TestRevealInFinderAndRescan(t *testing.T) {
	m := InitialModel()
	var revealed string
	m.revealFunc = func(p string) error {
		revealed = p
		return nil
	}

	next, _ := m.Update(scanCompleteMsg{results: []*scanner.ScanResult{
		{Path: "/tmp/big", Size: 5000},
		{Path: "/tmp/small", Size: 1000},
	}})
	m = next.(Model)

	// Press 'o' to reveal highlighted (largest) item
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected reveal cmd on pressing o")
	}
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(Model)
	if revealed != "/tmp/big" {
		t.Fatalf("expected /tmp/big to be revealed, got %q", revealed)
	}

	// Press 'R' to rescan
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	m = next.(Model)
	if !m.loading.IsLoading() {
		t.Fatal("expected loading state after pressing R")
	}
	if cmd == nil {
		t.Fatal("expected rescan batch cmd after pressing R")
	}
}
