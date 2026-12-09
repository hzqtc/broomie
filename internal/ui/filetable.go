package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"broomie/internal/scanner"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	tableStyle = baseStyle.BorderForeground(focusedBorderColor)

	activeFilterTabStyle = lipgloss.NewStyle().
				Foreground(highlightForegroundColor).
				Background(highlightColor).
				Bold(true).
				Padding(0, 1)

	inactiveFilterTabStyle = lipgloss.NewStyle().
				Foreground(borderColor).
				Padding(0, 1)
)

const (
	colPadding      = 2
	minTableHeight  = 3 // header (2 lines) + at least 1 row
	filterBarHeight = 1
)

type sortDir int

const (
	sortAsc sortDir = iota
	sortDesc
)

var columns = func() []column {
	cols := []column{}
	for i := range totalNumColumns {
		cols = append(cols, column(i))
	}
	return cols
}()

var minTableWidth = func() int {
	minWidth := 0
	for _, c := range columns {
		minWidth += c.width() + colPadding
	}
	return minWidth
}()

type FileTableModel struct {
	// Data
	results []*scanner.ScanResult
	visible []*scanner.ScanResult

	// UI component
	table table.Model

	// State
	sortColumn        column
	sortDir           sortDir
	categories        []scanner.Reason
	activeCategoryIdx int

	// Key bindings
	sortNext       key.Binding
	sortPrev       key.Binding
	toggleSortDir  key.Binding
	nextCategory   key.Binding
	prevCategory   key.Binding
	selectAll      key.Binding
	unselectAll    key.Binding
	toggleSelected key.Binding
}

func NewFileTableModel() FileTableModel {
	m := FileTableModel{
		table: table.New(
			table.WithFocused(true),
			table.WithStyles(getTableStyles()),
		),
		sortColumn:     colSize,
		sortDir:        sortDesc,
		categories:     []scanner.Reason{""},
		sortNext:       key.NewBinding(key.WithKeys("s")),
		sortPrev:       key.NewBinding(key.WithKeys("S")),
		toggleSortDir:  key.NewBinding(key.WithKeys("r")),
		nextCategory:   key.NewBinding(key.WithKeys("tab")),
		prevCategory:   key.NewBinding(key.WithKeys("shift+tab")),
		selectAll:      key.NewBinding(key.WithKeys("a")),
		unselectAll:    key.NewBinding(key.WithKeys("A")),
		toggleSelected: key.NewBinding(key.WithKeys(" ")),
	}
	m.updateColumns()
	return m
}

func getTableStyles() table.Styles {
	tableStyles := table.DefaultStyles()
	tableStyles.Header = tableStyles.Header.
		Foreground(highlightColor).
		BorderStyle(roundedBorder).
		BorderForeground(borderColor).
		BorderBottom(true).
		Bold(true)
	tableStyles.Selected = tableStyles.Selected.
		Foreground(highlightForegroundColor).
		Background(highlightColor).
		Bold(true)
	return tableStyles
}

func (m FileTableModel) Update(msg tea.Msg) (FileTableModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.sortNext):
			m.sortNextColumn()
		case key.Matches(msg, m.sortPrev):
			m.sortPrevColumn()
		case key.Matches(msg, m.toggleSortDir):
			if m.sortDir == sortAsc {
				m.sortDir = sortDesc
			} else {
				m.sortDir = sortAsc
			}
			// Needs to update column because sorting indicator changed
			m.updateColumns()
			m.sortRows()
		case key.Matches(msg, m.nextCategory):
			if len(m.categories) > 1 {
				m.activeCategoryIdx = (m.activeCategoryIdx + 1) % len(m.categories)
				m.table.SetCursor(0)
				m.UpdateRows()
			}
		case key.Matches(msg, m.prevCategory):
			if len(m.categories) > 1 {
				m.activeCategoryIdx = (m.activeCategoryIdx - 1 + len(m.categories)) % len(m.categories)
				m.table.SetCursor(0)
				m.UpdateRows()
			}
		case key.Matches(msg, m.selectAll):
			for _, s := range m.visible {
				s.Selected = true
			}
			m.UpdateRows()
		case key.Matches(msg, m.unselectAll):
			for _, s := range m.visible {
				s.Selected = false
			}
			m.UpdateRows()
		case key.Matches(msg, m.toggleSelected):
			cursor := m.table.Cursor()
			if cursor >= 0 && cursor < len(m.visible) {
				r := m.visible[cursor]
				r.Selected = !r.Selected
				m.UpdateRows()
			}
		default:
			m.table, _ = m.table.Update(msg)
		}
	}
	return m, nil
}

func (m FileTableModel) ActiveCategory() scanner.Reason {
	if m.activeCategoryIdx >= 0 && m.activeCategoryIdx < len(m.categories) {
		return m.categories[m.activeCategoryIdx]
	}
	return ""
}

func (m FileTableModel) categoryCounts() map[scanner.Reason]int {
	counts := make(map[scanner.Reason]int, len(m.categories))
	for _, r := range m.results {
		counts[r.Reason]++
	}
	return counts
}

func (m FileTableModel) renderFilterBar() string {
	counts := m.categoryCounts()
	var parts []string
	for i, cat := range m.categories {
		label := "All"
		count := len(m.results)
		if cat != "" {
			label = string(cat)
			count = counts[cat]
		}
		text := fmt.Sprintf("%s (%d)", label, count)
		if i == m.activeCategoryIdx {
			parts = append(parts, activeFilterTabStyle.Render(text))
		} else {
			parts = append(parts, inactiveFilterTabStyle.Render(text))
		}
	}

	bar := strings.Join(parts, " ")
	maxWidth := m.table.Width() + 2 // align with outer bordered table width
	if maxWidth > 0 && lipgloss.Width(bar) > maxWidth {
		active := m.ActiveCategory()
		label := "All"
		count := len(m.results)
		if active != "" {
			label = string(active)
			count = counts[active]
		}
		return fmt.Sprintf(
			" %s %s",
			activeFilterTabStyle.Render(fmt.Sprintf("%s (%d)", label, count)),
			inactiveFilterTabStyle.Render(fmt.Sprintf("(%d/%d • tab to cycle)", m.activeCategoryIdx+1, len(m.categories))),
		)
	}
	return " " + bar
}

func (m FileTableModel) View() string {
	return lipgloss.JoinVertical(lipgloss.Left, m.renderFilterBar(), tableStyle.Render(m.table.View()))
}

func (m *FileTableModel) SetDimensions(width, height int) {
	m.table.SetWidth(max(1, width))
	m.table.SetHeight(max(minTableHeight, height-filterBarHeight))
	m.updateColumns()
	m.UpdateRows()
}

func (m *FileTableModel) SetResults(results []*scanner.ScanResult) {
	m.results = results
	m.rebuildCategories()
	m.sortRows()
}

func (m *FileTableModel) rebuildCategories() {
	prev := m.ActiveCategory()
	seen := make(map[scanner.Reason]struct{})
	var reasons []scanner.Reason
	for _, r := range m.results {
		if r.Reason == "" {
			continue
		}
		if _, ok := seen[r.Reason]; !ok {
			seen[r.Reason] = struct{}{}
			reasons = append(reasons, r.Reason)
		}
	}
	slices.Sort(reasons)
	m.categories = append([]scanner.Reason{""}, reasons...)

	m.activeCategoryIdx = 0
	if prev != "" {
		if idx := slices.Index(m.categories, prev); idx >= 0 {
			m.activeCategoryIdx = idx
		}
	}
}

func (m *FileTableModel) SelectedResults() []*scanner.ScanResult {
	selected := []*scanner.ScanResult{}
	for _, r := range m.results {
		if r.Selected {
			selected = append(selected, r)
		}
	}
	return selected
}

func (m *FileTableModel) HighlightedResult() *scanner.ScanResult {
	cursor := m.table.Cursor()
	if cursor >= 0 && cursor < len(m.visible) {
		return m.visible[cursor]
	}
	return nil
}

func (m *FileTableModel) RemovePaths(paths map[string]struct{}) {
	if len(paths) == 0 {
		return
	}
	remaining := make([]*scanner.ScanResult, 0, len(m.results))
	for _, r := range m.results {
		if _, removed := paths[r.Path]; !removed {
			remaining = append(remaining, r)
		}
	}
	m.results = remaining
	m.rebuildCategories()
	m.UpdateRows()
}

func (m *FileTableModel) sortNextColumn() {
	newCol := m.sortColumn.nextColumn()
	for !newCol.sortable() {
		newCol = newCol.nextColumn()
	}
	m.sortColumn = newCol
	// Needs to update column because sorting indicator changed
	m.updateColumns()
	m.sortRows()
}

func (m *FileTableModel) sortPrevColumn() {
	newCol := m.sortColumn.prevColumn()
	for !newCol.sortable() {
		newCol = newCol.prevColumn()
	}
	m.sortColumn = newCol
	// Needs to update column because sorting indicator changed
	m.updateColumns()
	m.sortRows()
}

func (m *FileTableModel) sortRows() {
	switch m.sortColumn {
	case colPath:
		sort.Slice(m.results, func(i, j int) bool {
			if m.sortDir == sortAsc {
				return m.results[i].Path < m.results[j].Path
			}
			return m.results[i].Path > m.results[j].Path
		})
	case colDate:
		sort.Slice(m.results, func(i, j int) bool {
			if m.sortDir == sortAsc {
				return m.results[i].ModifiedDate.Before(m.results[j].ModifiedDate)
			}
			return m.results[i].ModifiedDate.After(m.results[j].ModifiedDate)
		})
	case colSize:
		sort.Slice(m.results, func(i, j int) bool {
			if m.sortDir == sortAsc {
				return m.results[i].Size < m.results[j].Size
			}
			return m.results[i].Size > m.results[j].Size
		})
	case colReason:
		sort.Slice(m.results, func(i, j int) bool {
			if m.sortDir == sortAsc {
				return string(m.results[i].Reason) < string(m.results[j].Reason)
			}
			return string(m.results[i].Reason) > string(m.results[j].Reason)
		})
	}
	m.UpdateRows()
}

func (m *FileTableModel) updateColumns() {
	additionalWidth := max(0, m.table.Width()-minTableWidth)
	tableCols := []table.Column{}
	for _, col := range columns {
		colTitle := col.String()
		colWidth := col.width()
		// Add sort indicator
		if col == m.sortColumn {
			if m.sortDir == sortAsc {
				colTitle = fmt.Sprintf("↑ %s", colTitle)
			} else {
				colTitle = fmt.Sprintf("↓ %s", colTitle)
			}
		}
		// Right align columns using visual display width (handles multi-byte arrows like ↑/↓)
		if col.rightAligned() {
			colTitle = lipgloss.NewStyle().Width(colWidth).Align(lipgloss.Right).Render(colTitle)
		}
		// If desc column is visible, it takes all remaining width
		if col == colPath {
			colWidth += additionalWidth
		}
		tableCols = append(tableCols, table.Column{Title: colTitle, Width: colWidth})
	}
	m.table.SetColumns(tableCols)
}

func (m *FileTableModel) UpdateRows() {
	active := m.ActiveCategory()
	m.visible = m.visible[:0]
	for _, r := range m.results {
		if active == "" || r.Reason == active {
			m.visible = append(m.visible, r)
		}
	}

	rows := make([]table.Row, len(m.visible))
	for i, r := range m.visible {
		rowData := []string{}
		for _, col := range columns {
			colData := col.getColumnData(r)
			if col.rightAligned() {
				colData = fmt.Sprintf("%*s", col.width(), colData)
			}
			rowData = append(rowData, colData)
		}
		rows[i] = table.Row(rowData)
	}
	m.table.SetRows(rows)

	// Reset cursor if it's out of bounds
	if m.table.Cursor() >= len(rows) {
		m.table.SetCursor(0)
	}
}
