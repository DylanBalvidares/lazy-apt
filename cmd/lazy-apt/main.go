package main

import (
	"fmt"
	"os"

	"github.com/charmbracelet/bubbletea"
	"lazy-apt/internal/apt"
	"lazy-apt/internal/execx"
	"lazy-apt/internal/flatpak"
	"lazy-apt/internal/service"
	"lazy-apt/internal/snap"
	"lazy-apt/internal/tui"
)

func main() {
	runner := execx.NewOSRunner()
	packages := service.New(
		apt.NewManager(runner),
		snap.NewManager(runner),
		flatpak.NewManager(runner),
	)

	program := tea.NewProgram(tui.NewModel(packages), tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "lazy-apt: %v\n", err)
		os.Exit(1)
	}
}
