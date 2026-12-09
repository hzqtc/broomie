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

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if m.pending == nil || len(m.pending.prompts) != 1 {
		t.Fatalf("expected 1-step pending confirmation, got %+v", m.pending)
	}

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = next.(Model)
	if m.pending != nil {
		t.Fatalf("expected nil pending after cancel, got %+v", m.pending)
	}
	if cmd != nil || len(trashed) != 0 {
		t.Fatalf("expected nothing to be trashed on cancel")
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

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	if !m.busy || cmd == nil {
		t.Fatal("expected busy state and trash cmd after confirming")
	}

	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(Model)
	if m.busy {
		t.Fatal("expected busy to be false after completion")
	}

	remaining := m.table.SelectedResults()
	if len(remaining) != 1 || remaining[0].Path != "/tmp/fail" {
		t.Fatalf("expected only /tmp/fail to remain, got %+v", remaining)
	}
	if !strings.Contains(m.selection.View(), "1 failed") {
		t.Fatalf("expected failure summary in info panel, got %q", m.selection.View())
	}
}

func TestPermanentDeleteRequiresDoubleConfirmation(t *testing.T) {
	m := InitialModel()
	var deleted []string
	m.deleteFunc = func(p string) error {
		deleted = append(deleted, p)
		return nil
	}

	next, _ := m.Update(scanCompleteMsg{results: []*scanner.ScanResult{
		{Path: "/tmp/dead", Size: 8192, Selected: true},
	}})
	m = next.(Model)

	// Press 'D' -> step 1 (2 prompts remaining)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	m = next.(Model)
	if m.pending == nil || len(m.pending.prompts) != 2 || cmd != nil {
		t.Fatalf("expected 2-step pending confirm and nil cmd, got %+v / %v", m.pending, cmd)
	}

	// First 'y' -> step 2 (1 prompt remaining; must NOT delete yet)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	if m.pending == nil || len(m.pending.prompts) != 1 || cmd != nil || len(deleted) != 0 {
		t.Fatalf("expected 1 prompt left without deleting yet, got %+v / %v / %v", m.pending, cmd, deleted)
	}

	// Second 'y' -> executes permanent delete
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	if !m.busy || cmd == nil {
		t.Fatal("expected busy state and delete cmd after second confirmation")
	}

	next, _ = m.Update(cmd())
	m = next.(Model)
	if len(deleted) != 1 || deleted[0] != "/tmp/dead" {
		t.Fatalf("expected /tmp/dead to be deleted, got %v", deleted)
	}
	if len(m.table.SelectedResults()) != 0 {
		t.Fatalf("expected deleted item removed from table")
	}
	if !strings.Contains(m.selection.View(), "Permanently deleted") {
		t.Fatalf("expected permanent delete status in info panel, got %q", m.selection.View())
	}
}

func TestPermanentDeleteCancelOnSecondStep(t *testing.T) {
	m := InitialModel()
	var deleted []string
	m.deleteFunc = func(p string) error {
		deleted = append(deleted, p)
		return nil
	}

	next, _ := m.Update(scanCompleteMsg{results: []*scanner.ScanResult{
		{Path: "/tmp/keep", Size: 8192, Selected: true},
	}})
	m = next.(Model)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)

	if m.pending != nil || cmd != nil || len(deleted) != 0 {
		t.Fatalf("expected cancel on esc at step 2")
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

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected reveal cmd on pressing o")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if revealed != "/tmp/big" {
		t.Fatalf("expected /tmp/big to be revealed, got %q", revealed)
	}

	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	m = next.(Model)
	if !m.loading.IsLoading() || cmd == nil {
		t.Fatal("expected loading state and rescan cmd after pressing R")
	}
}

func TestEmptyTrashFlowAndTrashSizeDisplay(t *testing.T) {
	m := InitialModel()
	var emptied bool
	m.trashSizeFunc = func() uint64 {
		if emptied {
			return 0
		}
		return 5 * 1024 * 1024
	}
	m.emptyTrashFunc = func() (int, int, error) {
		emptied = true
		return 3, 0, nil
	}

	next, _ := m.Update(scanCompleteMsg{results: []*scanner.ScanResult{}})
	m = next.(Model)
	next, _ = m.Update(trashSizeMsg{size: 5 * 1024 * 1024})
	m = next.(Model)
	if !strings.Contains(m.selection.View(), "Trash:") {
		t.Fatalf("expected Trash size in info panel, got %q", m.selection.View())
	}

	// Press 'E' -> 1-step pending confirmation
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'E'}})
	m = next.(Model)
	if m.pending == nil || len(m.pending.prompts) != 1 || cmd != nil {
		t.Fatalf("expected 1-step pending confirm for empty trash, got %+v", m.pending)
	}

	// Press 'y' -> runs emptyTrashCmd
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	if !m.busy || cmd == nil {
		t.Fatal("expected busy state and emptyTrash cmd")
	}

	next, cmd = m.Update(cmd())
	m = next.(Model)
	if !emptied || m.busy {
		t.Fatal("expected Trash to be emptied and busy cleared")
	}
	if !strings.Contains(m.selection.View(), "Emptied Trash") {
		t.Fatalf("expected Emptied Trash status, got %q", m.selection.View())
	}
}
