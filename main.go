package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"strings"

	"broomie/internal/model"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/pflag"
)

var (
	flagShowVersion = pflag.BoolP("version", "v", false, "Show app version")
	flagShowHelp    = pflag.BoolP("help", "h", false, "Show help message")
)

//go:embed .version
var version string

func main() {
	pflag.Parse()

	if *flagShowVersion {
		fmt.Print(version)
		os.Exit(0)
	}

	if *flagShowHelp {
		pflag.Usage()
		os.Exit(0)
	}

	logfile := "/tmp/broomie.log"
	f, err := os.OpenFile(logfile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatalf("failed to create log file: %v", err)
	}
	defer f.Close()
	// Send log output to the file
	log.SetOutput(f)

	// Render TUI and lipgloss styles to stderr so stdout stays clean for piping.
	lipgloss.SetDefaultRenderer(lipgloss.NewRenderer(os.Stderr))

	// The WithAltScreen() option provides a full-screen TUI experience.
	p := tea.NewProgram(model.InitialModel(), tea.WithAltScreen(), tea.WithOutput(os.Stderr))
	if m, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Alas, there's been an error: %v\n", err)
		os.Exit(1)
	} else if appModel, ok := m.(model.Model); ok && len(appModel.Output) > 0 {
		escaped := make([]string, len(appModel.Output))
		for i, p := range appModel.Output {
			escaped[i] = escapePath(p)
		}
		fmt.Printf("%s\n", strings.Join(escaped, "\n"))
	}
}

func escapePath(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r',
			'\\', '\'', '"', '`',
			'(', ')', '[', ']', '{', '}',
			'$', '~', '*', '?', '&', ';', '|', '<', '>', '!', '#', '=':
			sb.WriteByte('\\')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
