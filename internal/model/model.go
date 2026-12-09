package model

import (
	"broomie/internal/scanner"
	"broomie/internal/ui"
	"fmt"
	"log"
	"os/exec"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dustin/go-humanize"
)

type scanCompleteMsg struct {
	results []*scanner.ScanResult
}

type trashCompleteMsg struct {
	trashed    map[string]struct{}
	freedBytes uint64
	failed     int
}

type revealCompleteMsg struct {
	path string
	err  error
}

type Model struct {
	Output []string

	width           int
	height          int
	table           ui.FileTableModel
	selection       ui.InfoPanelModel
	loading         ui.LoadingModel
	confirmingTrash bool
	trashing        bool
	trashFunc       func(string) error
	revealFunc      func(string) error

	refresh      key.Binding
	quit         key.Binding
	quitAndPrint key.Binding
	trash        key.Binding
	reveal       key.Binding
	confirmYes   key.Binding
	confirmNo    key.Binding
}

func revealInFinder(path string) error {
	return exec.Command("open", "-R", path).Run()
}

func InitialModel() Model {
	return Model{
		table:        ui.NewFileTableModel(),
		selection:    ui.NewInfoPanelModel(),
		loading:      ui.NewLoadingModel(),
		trashFunc:    scanner.MoveToTrash,
		revealFunc:   revealInFinder,
		refresh:      key.NewBinding(key.WithKeys("R")),
		quit:         key.NewBinding(key.WithKeys("q", "ctrl+c")),
		quitAndPrint: key.NewBinding(key.WithKeys("X")),
		trash:        key.NewBinding(key.WithKeys("d")),
		reveal:       key.NewBinding(key.WithKeys("o")),
		confirmYes:   key.NewBinding(key.WithKeys("y")),
		confirmNo:    key.NewBinding(key.WithKeys("n", "esc")),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.scan, m.loading.StartLoading())
}

func (m *Model) scan() tea.Msg {
	r := scanner.ScanForJunk(m.loading.Progress())
	return scanCompleteMsg{results: r}
}

func (m Model) trashSelectedCmd(selected []*scanner.ScanResult) tea.Cmd {
	trashFn := m.trashFunc
	return func() tea.Msg {
		trashed := make(map[string]struct{}, len(selected))
		var freedBytes uint64
		var failed int
		for _, r := range selected {
			if err := trashFn(r.Path); err != nil {
				log.Printf("failed to move %s to Trash: %v", r.Path, err)
				failed++
				continue
			}
			trashed[r.Path] = struct{}{}
			freedBytes += r.Size
		}
		return trashCompleteMsg{
			trashed:    trashed,
			freedBytes: freedBytes,
			failed:     failed,
		}
	}
}

func (m Model) revealCmd(path string) tea.Cmd {
	revealFn := m.revealFunc
	return func() tea.Msg {
		return revealCompleteMsg{path: path, err: revealFn(path)}
	}
}

func pluralizeItems(n int) string {
	if n == 1 {
		return "item"
	}
	return "items"
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.selection.SetWidth(m.width)
		tableWidth := max(1, m.width-2)
		tableHeight := max(1, m.height-2-lipgloss.Height(m.selection.View()))
		m.table.SetDimensions(tableWidth, tableHeight)

	case spinner.TickMsg:
		m.loading, cmd = m.loading.Update(msg)
		cmds = append(cmds, cmd)

	case scanCompleteMsg:
		m.table.SetResults(msg.results)
		m.selection.SetSelection(m.table.SelectedResults())
		m.selection.RefreshDiskUsage()
		m.loading.StopLoading()

	case revealCompleteMsg:
		if msg.err != nil {
			log.Printf("failed to reveal %s in Finder: %v", msg.path, msg.err)
			m.selection.SetStatus("Failed to reveal in Finder (see ~/Library/Logs/broomie.log)")
		}

	case trashCompleteMsg:
		m.trashing = false
		m.table.RemovePaths(msg.trashed)
		m.selection.SetSelection(m.table.SelectedResults())
		m.selection.RefreshDiskUsage()

		trashedCount := len(msg.trashed)
		if msg.failed == 0 {
			m.selection.SetStatus(fmt.Sprintf(
				"Moved %s %s (%s) to Trash",
				ui.FormatKey(fmt.Sprintf("%d", trashedCount)),
				pluralizeItems(trashedCount),
				ui.FormatKey(humanize.Bytes(msg.freedBytes)),
			))
		} else {
			total := trashedCount + msg.failed
			m.selection.SetStatus(fmt.Sprintf(
				"Moved %s/%d items to Trash (%d failed — see ~/Library/Logs/broomie.log)",
				ui.FormatKey(fmt.Sprintf("%d", trashedCount)),
				total,
				msg.failed,
			))
		}

	case tea.KeyMsg:
		if key.Matches(msg, m.quit) {
			return m, tea.Quit
		}
		if m.loading.IsLoading() || m.trashing {
			return m, nil
		}

		if m.confirmingTrash {
			switch {
			case key.Matches(msg, m.confirmYes):
				selected := m.table.SelectedResults()
				m.confirmingTrash = false
				if len(selected) == 0 {
					m.selection.SetStatus("")
					return m, nil
				}
				m.trashing = true
				m.selection.SetStatus(fmt.Sprintf(
					"Moving %s %s to Trash...",
					ui.FormatKey(fmt.Sprintf("%d", len(selected))),
					pluralizeItems(len(selected)),
				))
				return m, m.trashSelectedCmd(selected)
			case key.Matches(msg, m.confirmNo):
				m.confirmingTrash = false
				m.selection.SetStatus("")
			}
			return m, nil
		}

		// Clear any previous status banner on the next interaction.
		m.selection.SetStatus("")

		switch {
		case key.Matches(msg, m.quitAndPrint):
			for _, r := range m.table.SelectedResults() {
				m.Output = append(m.Output, r.Path)
			}
			return m, tea.Quit
		case key.Matches(msg, m.refresh):
			m.selection.SetSelection(nil)
			return m, tea.Batch(m.scan, m.loading.StartLoading())
		case key.Matches(msg, m.reveal):
			if r := m.table.HighlightedResult(); r != nil {
				return m, m.revealCmd(r.Path)
			}
		case key.Matches(msg, m.trash):
			selected := m.table.SelectedResults()
			if len(selected) > 0 {
				var totalSize uint64
				for _, r := range selected {
					totalSize += r.Size
				}
				m.confirmingTrash = true
				m.selection.SetStatus(fmt.Sprintf(
					"Move %s %s (%s) to Trash? %s yes | %s cancel",
					ui.FormatKey(fmt.Sprintf("%d", len(selected))),
					pluralizeItems(len(selected)),
					ui.FormatKey(humanize.Bytes(totalSize)),
					ui.FormatKey("y"),
					ui.FormatKey("n/esc"),
				))
			}
		default:
			m.table, cmd = m.table.Update(msg)
			m.selection.SetSelection(m.table.SelectedResults())
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

func (m Model) View() string {
	if loading := m.loading.View(); loading != "" {
		return loading
	}
	return lipgloss.JoinVertical(lipgloss.Left, m.table.View(), m.selection.View())
}
