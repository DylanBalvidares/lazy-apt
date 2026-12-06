package main

import (
	"fmt"
	"os"

	"github.com/charmbracelet/bubbletea"
	"lazy-apt/internal/apt"
	"lazy-apt/internal/service"
	"lazy-apt/internal/tui"
)

func main() {
	runner := apt.NewOSRunner()
	catalog := apt.NewCatalog(runner)
	packages := service.NewPackages(catalog)
	operations := service.NewOperations(apt.NewOperations(runner))

	program := tea.NewProgram(tui.NewModel(packages, operations), tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "lazy-apt: %v\n", err)
		os.Exit(1)
	}
}
