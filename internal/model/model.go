package model

import (
	"broomie/internal/scanner"
	"broomie/internal/ui"
	"fmt"
	"log"
	"os"
	"os/exec"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dustin/go-humanize"
)

type pendingConfirm struct {
	prompts []string
	busyMsg string
	run     func() tea.Cmd
}

type scanCompleteMsg struct {
	results []*scanner.ScanResult
}

type trashSizeMsg struct {
	size uint64
}

type emptyTrashCompleteMsg struct {
	removed  int
	failed   int
	prevSize uint64
	err      error
}

type removeCompleteMsg struct {
	permanent  bool
	removed    map[string]struct{}
	freedBytes uint64
	failed     int
}

type revealCompleteMsg struct {
	path string
	err  error
}

type Model struct {
	Output []string

	width          int
	height         int
	table          ui.FileTableModel
	selection      ui.InfoPanelModel
	loading        ui.LoadingModel
	pending        *pendingConfirm
	busy           bool
	trashFunc      func(string) error
	deleteFunc     func(string) error
	revealFunc     func(string) error
	trashSizeFunc  func() uint64
	emptyTrashFunc func() (int, int, error)

	refresh         key.Binding
	quit            key.Binding
	quitAndPrint    key.Binding
	trash           key.Binding
	deletePermanent key.Binding
	emptyTrash      key.Binding
	reveal          key.Binding
	confirmYes      key.Binding
	confirmNo       key.Binding
}

func revealInFinder(path string) error {
	return exec.Command("open", "-R", path).Run()
}

func InitialModel() Model {
	return Model{
		table:           ui.NewFileTableModel(),
		selection:       ui.NewInfoPanelModel(),
		loading:         ui.NewLoadingModel(),
		trashFunc:       scanner.MoveToTrash,
		deleteFunc:      os.RemoveAll,
		revealFunc:      revealInFinder,
		trashSizeFunc:   scanner.TrashSize,
		emptyTrashFunc:  scanner.EmptyTrash,
		refresh:         key.NewBinding(key.WithKeys("R")),
		quit:            key.NewBinding(key.WithKeys("q", "ctrl+c")),
		quitAndPrint:    key.NewBinding(key.WithKeys("X")),
		trash:           key.NewBinding(key.WithKeys("d")),
		deletePermanent: key.NewBinding(key.WithKeys("D")),
		emptyTrash:      key.NewBinding(key.WithKeys("E")),
		reveal:          key.NewBinding(key.WithKeys("o")),
		confirmYes:      key.NewBinding(key.WithKeys("y")),
		confirmNo:       key.NewBinding(key.WithKeys("n", "esc")),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.scan, m.fetchTrashSizeCmd(), m.loading.StartLoading())
}

func (m *Model) scan() tea.Msg {
	return scanCompleteMsg{results: scanner.ScanForJunk(m.loading.Progress())}
}

func (m Model) fetchTrashSizeCmd() tea.Cmd {
	fn := m.trashSizeFunc
	return func() tea.Msg { return trashSizeMsg{size: fn()} }
}

func (m Model) emptyTrashCmd(prevSize uint64) tea.Cmd {
	fn := m.emptyTrashFunc
	return func() tea.Msg {
		removed, failed, err := fn()
		return emptyTrashCompleteMsg{removed: removed, failed: failed, prevSize: prevSize, err: err}
	}
}

func (m Model) removeSelectedCmd(selected []*scanner.ScanResult, permanent bool) tea.Cmd {
	fn, action := m.trashFunc, "move to Trash"
	if permanent {
		fn, action = m.deleteFunc, "permanently delete"
	}
	return func() tea.Msg {
		removed := make(map[string]struct{}, len(selected))
		var freedBytes uint64
		var failed int
		for _, r := range selected {
			if err := fn(r.Path); err != nil {
				log.Printf("failed to %s %s: %v", action, r.Path, err)
				failed++
				continue
			}
			removed[r.Path] = struct{}{}
			freedBytes += r.Size
		}
		return removeCompleteMsg{permanent: permanent, removed: removed, freedBytes: freedBytes, failed: failed}
	}
}

func (m Model) revealCmd(path string) tea.Cmd {
	fn := m.revealFunc
	return func() tea.Msg { return revealCompleteMsg{path: path, err: fn(path)} }
}

func (m *Model) startConfirm(c pendingConfirm) {
	m.pending = &c
	m.selection.SetStatus(c.prompts[0])
}

func pluralizeItems(n int) string {
	if n == 1 {
		return "item"
	}
	return "items"
}

func totalSelectedSize(selected []*scanner.ScanResult) uint64 {
	var total uint64
	for _, r := range selected {
		total += r.Size
	}
	return total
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
		m.table.SetDimensions(max(1, m.width-2), max(1, m.height-2-lipgloss.Height(m.selection.View())))

	case spinner.TickMsg:
		m.loading, cmd = m.loading.Update(msg)
		cmds = append(cmds, cmd)

	case scanCompleteMsg:
		m.table.SetResults(msg.results)
		m.selection.SetSelection(m.table.SelectedResults())
		m.selection.RefreshDiskUsage()
		m.loading.StopLoading()

	case trashSizeMsg:
		m.selection.SetTrashSize(msg.size)

	case revealCompleteMsg:
		if msg.err != nil {
			log.Printf("failed to reveal %s in Finder: %v", msg.path, msg.err)
			m.selection.SetStatus("Failed to reveal in Finder (see ~/Library/Logs/broomie.log)")
		}

	case emptyTrashCompleteMsg:
		m.busy = false
		m.selection.RefreshDiskUsage()
		cmds = append(cmds, m.fetchTrashSizeCmd())
		m.selection.SetStatus(formatEmptyTrashStatus(msg))

	case removeCompleteMsg:
		m.busy = false
		m.table.RemovePaths(msg.removed)
		m.selection.SetSelection(m.table.SelectedResults())
		m.selection.RefreshDiskUsage()
		if !msg.permanent && len(msg.removed) > 0 {
			cmds = append(cmds, m.fetchTrashSizeCmd())
		}
		m.selection.SetStatus(formatRemoveStatus(msg))

	case tea.KeyMsg:
		if key.Matches(msg, m.quit) {
			return m, tea.Quit
		}
		if m.loading.IsLoading() || m.busy {
			return m, nil
		}

		if m.pending != nil {
			switch {
			case key.Matches(msg, m.confirmYes):
				if len(m.pending.prompts) > 1 {
					next := *m.pending
					next.prompts = next.prompts[1:]
					m.pending = &next
					m.selection.SetStatus(next.prompts[0])
					return m, nil
				}
				action := m.pending
				m.pending = nil
				m.busy = true
				m.selection.SetStatus(action.busyMsg)
				return m, action.run()
			case key.Matches(msg, m.confirmNo):
				m.pending = nil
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
			return m, tea.Batch(m.scan, m.fetchTrashSizeCmd(), m.loading.StartLoading())
		case key.Matches(msg, m.reveal):
			if r := m.table.HighlightedResult(); r != nil {
				return m, m.revealCmd(r.Path)
			}
		case key.Matches(msg, m.emptyTrash):
			prevSize := m.selection.TrashSize()
			prompt := fmt.Sprintf("Empty Trash? Cannot be undone! %s yes | %s cancel", ui.FormatKey("y"), ui.FormatKey("n/esc"))
			if prevSize > 0 {
				prompt = fmt.Sprintf("Empty Trash (%s)? Cannot be undone! %s yes | %s cancel",
					ui.FormatKey(humanize.Bytes(prevSize)), ui.FormatKey("y"), ui.FormatKey("n/esc"))
			}
			m.startConfirm(pendingConfirm{
				prompts: []string{prompt},
				busyMsg: "Emptying Trash...",
				run:     func() tea.Cmd { return m.emptyTrashCmd(prevSize) },
			})
		case key.Matches(msg, m.trash):
			if selected := m.table.SelectedResults(); len(selected) > 0 {
				count, size := ui.FormatKey(fmt.Sprintf("%d", len(selected))), ui.FormatKey(humanize.Bytes(totalSelectedSize(selected)))
				items := pluralizeItems(len(selected))
				m.startConfirm(pendingConfirm{
					prompts: []string{
						fmt.Sprintf("Move %s %s (%s) to Trash? %s yes | %s cancel", count, items, size, ui.FormatKey("y"), ui.FormatKey("n/esc")),
					},
					busyMsg: fmt.Sprintf("Moving %s %s to Trash...", count, items),
					run:     func() tea.Cmd { return m.removeSelectedCmd(selected, false) },
				})
			}
		case key.Matches(msg, m.deletePermanent):
			if selected := m.table.SelectedResults(); len(selected) > 0 {
				count, size := ui.FormatKey(fmt.Sprintf("%d", len(selected))), ui.FormatKey(humanize.Bytes(totalSelectedSize(selected)))
				items := pluralizeItems(len(selected))
				m.startConfirm(pendingConfirm{
					prompts: []string{
						fmt.Sprintf("Permanently delete %s %s (%s)? Cannot be undone! %s continue | %s cancel", count, items, size, ui.FormatKey("y"), ui.FormatKey("n/esc")),
						fmt.Sprintf("Confirm again: PERMANENTLY delete %s %s (%s)? %s DELETE | %s cancel", count, items, size, ui.FormatKey("y"), ui.FormatKey("n/esc")),
					},
					busyMsg: fmt.Sprintf("Permanently deleting %s %s...", count, items),
					run:     func() tea.Cmd { return m.removeSelectedCmd(selected, true) },
				})
			}
		default:
			m.table, cmd = m.table.Update(msg)
			m.selection.SetSelection(m.table.SelectedResults())
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

func formatRemoveStatus(msg removeCompleteMsg) string {
	n := len(msg.removed)
	verb, dest := "Moved", " to Trash"
	if msg.permanent {
		verb, dest = "Permanently deleted", ""
	}
	if msg.failed == 0 {
		return fmt.Sprintf("%s %s %s (%s)%s",
			verb, ui.FormatKey(fmt.Sprintf("%d", n)), pluralizeItems(n), ui.FormatKey(humanize.Bytes(msg.freedBytes)), dest)
	}
	return fmt.Sprintf("%s %s/%d items%s (%d failed — see ~/Library/Logs/broomie.log)",
		verb, ui.FormatKey(fmt.Sprintf("%d", n)), n+msg.failed, dest, msg.failed)
}

func formatEmptyTrashStatus(msg emptyTrashCompleteMsg) string {
	if msg.err != nil {
		log.Printf("failed to empty Trash: %v", msg.err)
		return "Failed to empty Trash (check Full Disk Access — see ~/Library/Logs/broomie.log)"
	}
	if msg.removed == 0 && msg.failed == 0 {
		return "Trash is already empty"
	}
	count := ui.FormatKey(fmt.Sprintf("%d", msg.removed))
	items := pluralizeItems(msg.removed)
	if msg.failed > 0 {
		return fmt.Sprintf("Emptied Trash: removed %s %s (%d failed — see ~/Library/Logs/broomie.log)", count, items, msg.failed)
	}
	if msg.prevSize > 0 {
		return fmt.Sprintf("Emptied Trash (removed %s %s, freed %s)", count, items, ui.FormatKey(humanize.Bytes(msg.prevSize)))
	}
	return fmt.Sprintf("Emptied Trash (removed %s %s)", count, items)
}

func (m Model) View() string {
	if loading := m.loading.View(); loading != "" {
		return loading
	}
	return lipgloss.JoinVertical(lipgloss.Left, m.table.View(), m.selection.View())
}
