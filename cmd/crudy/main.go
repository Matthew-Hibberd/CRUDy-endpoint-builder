package main

import (
	"fmt"
	"os"

	"apix/internal/app"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	model, err := app.NewModel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to start: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "runtime error: %v\n", err)
		os.Exit(1)
	}
}
