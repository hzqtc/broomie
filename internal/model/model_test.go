package model

import (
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
