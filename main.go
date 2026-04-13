package main

import (
	"fmt"
	"log"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	args := os.Args[1:]

	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: analizer-tui <logfile> [logfile2 ...]")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Keybindings:")
		fmt.Fprintln(os.Stderr, "  f / ctrl+f   open filter bar (regex)")
		fmt.Fprintln(os.Stderr, "  /            open search bar (n/N to navigate)")
		fmt.Fprintln(os.Stderr, "  tab          cycle log-level visibility")
		fmt.Fprintln(os.Stderr, "  t            toggle live tail")
		fmt.Fprintln(os.Stderr, "  g / G        jump to top / bottom")
		fmt.Fprintln(os.Stderr, "  esc          clear filter / exit bar")
		fmt.Fprintln(os.Stderr, "  q / ctrl+c   quit")
		os.Exit(1)
	}

	// For now, open the first file (multi-file support can be added later)
	filePath := args[0]

	m := initialModel(filePath)

	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
