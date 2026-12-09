package ui

import (
	"broomie/internal/scanner"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDefaultSortBySizeDesc(t *testing.T) {
	m := NewFileTableModel()
	if m.sortColumn != colSize || m.sortDir != sortDesc {
		t.Fatalf("default sort = (%v, %v), want (colSize, sortDesc)", m.sortColumn, m.sortDir)
	}

	m.SetResults([]*scanner.ScanResult{
		{Path: "/small", Size: 100},
		{Path: "/large", Size: 1000},
		{Path: "/medium", Size: 500},
	})

	if m.results[0].Path != "/large" || m.results[1].Path != "/medium" || m.results[2].Path != "/small" {
		t.Fatalf("unexpected sort order: %+v", m.results)
	}
}

func TestRenderStorageBar(t *testing.T) {
	bar := renderStorageBar(100, 60, 10, 20, 10)
	// Strip ANSI styles by counting bar runes directly
	filled := strings.Count(bar, "▰")
	empty := strings.Count(bar, "▱")
	if filled != 6 || empty != 4 {
		t.Fatalf("renderStorageBar(100, 60, 10, 20, 10) got %d filled and %d empty runes, want 6 and 4", filled, empty)
	}

	// Small non-zero trash and freeing still render within total width
	barSmall := renderStorageBar(1000, 500, 1, 1, 10)
	if strings.Count(barSmall, "▰") != 5 || strings.Count(barSmall, "▱") != 5 {
		t.Fatalf("unexpected rune counts for small trash/freeing: %q", barSmall)
	}

	// Disk usage helper returns non-zero total on /
	du := getDiskUsage("/")
	if du.total == 0 {
		t.Fatal("expected non-zero total disk usage on /")
	}
}

func TestComputeStorageBarWidth(t *testing.T) {
	if got := computeStorageBarWidth(0, 60); got != defaultStorageBarWidth {
		t.Fatalf("width=0: got %d, want %d", got, defaultStorageBarWidth)
	}
	if got := computeStorageBarWidth(70, 65); got != minStorageBarWidth {
		t.Fatalf("narrow: got %d, want %d", got, minStorageBarWidth)
	}
	if got := computeStorageBarWidth(120, 66); got != 50 {
		t.Fatalf("normal: got %d, want 50", got)
	}
	if got := computeStorageBarWidth(300, 66); got != maxStorageBarWidth {
		t.Fatalf("wide: got %d, want %d", got, maxStorageBarWidth)
	}
}

func TestSmallTerminalDimensions(t *testing.T) {
	m := NewFileTableModel()
	m.SetDimensions(10, -5)
	if m.table.Width() < 1 || m.table.Height() < 1 {
		t.Fatalf("expected positive dimensions, got %dx%d", m.table.Width(), m.table.Height())
	}
	for _, col := range m.table.Columns() {
		if col.Width <= 0 {
			t.Fatalf("expected positive column width for %q, got %d", col.Title, col.Width)
		}
	}
}

func TestShortenHome(t *testing.T) {
	home := "/Users/alice"
	if got := shortenHome("/Users/alice/Library/Caches/foo", home); got != "~/Library/Caches/foo" {
		t.Fatalf("got %q, want ~/Library/Caches/foo", got)
	}
	if got := shortenHome("/Users/alice", home); got != "~" {
		t.Fatalf("got %q, want ~", got)
	}
	if got := shortenHome("/Users/alice2/foo", home); got != "/Users/alice2/foo" {
		t.Fatalf("prefix mismatch should not shorten: got %q", got)
	}
	if got := shortenHome("/private/tmp/bar", home); got != "/private/tmp/bar" {
		t.Fatalf("non-home path should stay unchanged: got %q", got)
	}
}

func TestCategoryFilterTabAndSelectVisible(t *testing.T) {
	m := NewFileTableModel()
	m.SetResults([]*scanner.ScanResult{
		{Path: "/cache/a", Size: 300, Reason: scanner.Cache},
		{Path: "/dev/b", Size: 200, Reason: scanner.DevCache},
		{Path: "/cache/c", Size: 100, Reason: scanner.Cache},
	})

	if m.ActiveCategory() != "" || len(m.visible) != 3 {
		t.Fatalf("expected All with 3 visible, got %q (%d)", m.ActiveCategory(), len(m.visible))
	}

	// Press Tab -> first category ("Cache")
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.ActiveCategory() != scanner.Cache || len(m.visible) != 2 {
		t.Fatalf("expected Cache with 2 visible, got %q (%d)", m.ActiveCategory(), len(m.visible))
	}
	if !strings.Contains(m.View(), "Cache (2)") {
		t.Fatalf("expected filter bar indicator in view, got %q", m.View())
	}

	// Press 'a' -> should only select the 2 visible Cache items, not DevCache
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	selected := m.SelectedResults()
	if len(selected) != 2 {
		t.Fatalf("expected 2 selected items, got %d", len(selected))
	}
	for _, r := range selected {
		if r.Reason != scanner.Cache {
			t.Fatalf("expected only Cache items selected, got %v", r.Reason)
		}
	}

	// Press Tab -> "Dev Cache"
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.ActiveCategory() != scanner.DevCache || len(m.visible) != 1 {
		t.Fatalf("expected DevCache with 1 visible, got %q (%d)", m.ActiveCategory(), len(m.visible))
	}

	// Press Tab -> wraps back to All
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.ActiveCategory() != "" || len(m.visible) != 3 {
		t.Fatalf("expected wrap to All with 3 visible, got %q (%d)", m.ActiveCategory(), len(m.visible))
	}
}
