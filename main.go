package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/softovick/dgus-tui/internal/doc"
)

var version = "0.1.1"

const usage = `dgus-tui — terminal editor for DWIN DGUS II project YAML.

Usage:
  dgus-tui [--project PATH] [--emulator]

Options:
  --project PATH   project.yaml to open (default: a sibling demo when present,
                   otherwise a new in-memory project.yaml)
  --emulator       use the in-memory FakeDisplay instead of a serial port
  -V, --version    print the version
  -h, --help       show this help

Keys are listed in the footer. The document is edited in memory; s writes a
canonical YAML (comments are lost) and b compiles out/DWIN_SET.
`

func main() {
	flag.Usage = func() { fmt.Fprint(os.Stdout, usage) }
	project := flag.String("project", "", "path to project.yaml")
	emulator := flag.Bool("emulator", false, "use the in-memory FakeDisplay")
	showVersion := flag.Bool("V", false, "print the version")
	flag.BoolVar(showVersion, "version", false, "print the version")
	flag.Parse()
	if *showVersion {
		fmt.Printf("dgus-tui %s\n", version)
		return
	}

	path := *project
	if path == "" && flag.NArg() > 0 {
		path = flag.Arg(0)
	}
	if path == "" {
		path = defaultProject()
	}

	var document *doc.Document
	if path == "" {
		path = "project.yaml"
		document = doc.New(path)
	} else {
		var err error
		document, err = doc.Load(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dgus-tui: %v\n", err)
			os.Exit(1)
		}
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	document.Path = path

	m := newModel(document)
	m.emulator = *emulator
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "dgus-tui: %v\n", err)
		os.Exit(1)
	}
}

func defaultProject() string {
	for _, path := range []string{"../dwin-go/demo/project.yaml", "demo/project.yaml"} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
