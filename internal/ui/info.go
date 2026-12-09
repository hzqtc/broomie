package ui

import (
	"broomie/internal/scanner"
	"fmt"
	"strings"
	"syscall"

	"github.com/charmbracelet/lipgloss"
	"github.com/dustin/go-humanize"
)

const (
	defaultStorageBarWidth = 40
	minStorageBarWidth     = 10
	maxStorageBarWidth     = 80
)

type diskUsage struct {
	total uint64
	used  uint64
}

type InfoPanelModel struct {
	selection []*scanner.ScanResult
	disk      diskUsage
	trashSize uint64
	width     int
	status    string
}

var (
	infoPanelStyle = lipgloss.NewStyle().
			Padding(1 /* vertical */, 2 /* horizontal */)

	usedBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#E0E0E0"))

	trashBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#E06C75"))

	freeingBarStyle = lipgloss.NewStyle().
			Foreground(highlightColor)

	freeBarStyle = lipgloss.NewStyle().
			Foreground(borderColor)
)

func NewInfoPanelModel() InfoPanelModel {
	return InfoPanelModel{
		disk: getDiskUsage("/"),
	}
}

func getDiskUsage(path string) diskUsage {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return diskUsage{}
	}
	total := stat.Blocks * uint64(stat.Bsize)
	avail := stat.Bavail * uint64(stat.Bsize)
	var used uint64
	if total > avail {
		used = total - avail
	}
	return diskUsage{
		total: total,
		used:  used,
	}
}

func (m *InfoPanelModel) SetSelection(results []*scanner.ScanResult) {
	m.selection = results
}

func (m *InfoPanelModel) SetWidth(w int) {
	m.width = w
}

func (m *InfoPanelModel) SetStatus(status string) {
	m.status = status
}

func (m *InfoPanelModel) RefreshDiskUsage() {
	m.disk = getDiskUsage("/")
}

func (m *InfoPanelModel) SetTrashSize(size uint64) {
	m.trashSize = size
}

func (m InfoPanelModel) TrashSize() uint64 {
	return m.trashSize
}

func FormatKey(k string) string {
	return keyStyle.Render(k)
}

func computeStorageBarWidth(panelWidth, reservedWidth int) int {
	if panelWidth <= 0 {
		return defaultStorageBarWidth
	}
	available := panelWidth - infoPanelStyle.GetHorizontalFrameSize() - reservedWidth
	if available < minStorageBarWidth {
		return minStorageBarWidth
	}
	if available > maxStorageBarWidth {
		return maxStorageBarWidth
	}
	return available
}

func renderStorageBar(total, used, trash, freeing uint64, width int) string {
	if total == 0 || width <= 0 {
		return ""
	}
	if used > total {
		used = total
	}
	if trash > used {
		trash = used
	}
	if freeing > used-trash {
		freeing = used - trash
	}

	usedSlots := int(float64(used) / float64(total) * float64(width))
	if used > 0 && usedSlots == 0 {
		usedSlots = 1
	}
	if usedSlots > width {
		usedSlots = width
	}

	trashSlots := int(float64(trash) / float64(total) * float64(width))
	if trash > 0 && trashSlots == 0 {
		trashSlots = 1
	}
	if trashSlots > usedSlots {
		trashSlots = usedSlots
	}

	freeingSlots := int(float64(freeing) / float64(total) * float64(width))
	if freeing > 0 && freeingSlots == 0 {
		freeingSlots = 1
	}
	if freeingSlots > usedSlots-trashSlots {
		freeingSlots = usedSlots - trashSlots
	}

	remainingUsedSlots := usedSlots - trashSlots - freeingSlots
	freeSlots := width - usedSlots

	return usedBarStyle.Render(strings.Repeat("▰", remainingUsedSlots)) +
		trashBarStyle.Render(strings.Repeat("▰", trashSlots)) +
		freeingBarStyle.Render(strings.Repeat("▰", freeingSlots)) +
		freeBarStyle.Render(strings.Repeat("▱", freeSlots))
}

func (m InfoPanelModel) View() string {
	var totalSize uint64
	for _, r := range m.selection {
		totalSize += r.Size
	}
	itemWord := "items"
	if len(m.selection) == 1 {
		itemWord = "item"
	}

	var sb strings.Builder
	if m.status != "" {
		sb.WriteString(m.status + "\n")
	} else {
		sb.WriteString(fmt.Sprintf(
			"%s quit | %s print | %s/%s trash/del | %s empty trash | %s reveal | %s rescan | %s filter | %s/%s sort | %s rev | %s toggle | %s/%s all/none\n",
			keyStyle.Render("q"),
			keyStyle.Render("X"),
			keyStyle.Render("d"),
			keyStyle.Render("D"),
			keyStyle.Render("E"),
			keyStyle.Render("o"),
			keyStyle.Render("R"),
			keyStyle.Render("tab"),
			keyStyle.Render("s"),
			keyStyle.Render("S"),
			keyStyle.Render("r"),
			keyStyle.Render("<space>"),
			keyStyle.Render("a"),
			keyStyle.Render("A"),
		))
	}

	trashPart := ""
	if m.trashSize > 0 {
		trashPart = fmt.Sprintf(" | Trash: %s", trashBarStyle.Render(humanize.Bytes(m.trashSize)))
	}

	if m.disk.total > 0 {
		prefix := "Storage: "
		suffix := fmt.Sprintf(
			" %s / %s used%s | Selected: %s %s (freeing %s)",
			usedBarStyle.Render(humanize.Bytes(m.disk.used)),
			humanize.Bytes(m.disk.total),
			trashPart,
			keyStyle.Render(fmt.Sprintf("%d", len(m.selection))),
			itemWord,
			keyStyle.Render(humanize.Bytes(totalSize)),
		)
		barWidth := computeStorageBarWidth(m.width, lipgloss.Width(prefix)+lipgloss.Width(suffix))
		bar := renderStorageBar(m.disk.total, m.disk.used, m.trashSize, totalSize, barWidth)
		sb.WriteString(prefix + bar + suffix + "\n")
	} else {
		sb.WriteString(fmt.Sprintf(
			"Selected: %s %s (freeing %s)%s\n",
			keyStyle.Render(fmt.Sprintf("%d", len(m.selection))),
			itemWord,
			keyStyle.Render(humanize.Bytes(totalSize)),
			trashPart,
		))
	}

	style := infoPanelStyle
	if m.width > 0 {
		style = style.Width(m.width)
	}
	return style.Render(sb.String())
}
