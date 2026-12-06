package tui

import "github.com/charmbracelet/lipgloss"

type themeColors struct {
	accent   lipgloss.AdaptiveColor
	success  lipgloss.AdaptiveColor
	warning  lipgloss.AdaptiveColor
	danger   lipgloss.AdaptiveColor
	text     lipgloss.AdaptiveColor
	muted    lipgloss.AdaptiveColor
	border   lipgloss.AdaptiveColor
	selected lipgloss.AdaptiveColor
}

var colors = themeColors{
	accent:   lipgloss.AdaptiveColor{Light: "#0969DA", Dark: "#6CB6FF"},
	success:  lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#7EE787"},
	warning:  lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#E3B341"},
	danger:   lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#FF7B72"},
	text:     lipgloss.AdaptiveColor{Light: "#1F2328", Dark: "#E6EDF3"},
	muted:    lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#8B949E"},
	border:   lipgloss.AdaptiveColor{Light: "#D0D7DE", Dark: "#30363D"},
	selected: lipgloss.AdaptiveColor{Light: "#CFE8FF", Dark: "#1F3A5F"},
}

func panelStyle(targetWidth, targetHeight int, focused bool) lipgloss.Style {
	if targetWidth < 4 {
		targetWidth = 4
	}
	if targetHeight < 2 {
		targetHeight = 2
	}
	borderColor := colors.border
	if focused {
		borderColor = colors.accent
	}
	return lipgloss.NewStyle().
		Width(targetWidth-2).
		Height(targetHeight-2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(0, 1)
}

func styleTitle(value string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(colors.accent).Render(value)
}

func styleMuted(value string) string {
	return lipgloss.NewStyle().Foreground(colors.muted).Render(value)
}

func styleState(value string, installed bool) string {
	color := colors.warning
	if installed {
		color = colors.success
	}
	return lipgloss.NewStyle().Foreground(color).Render(value)
}

func styleDanger(value string) string {
	return lipgloss.NewStyle().Foreground(colors.danger).Bold(true).Render(value)
}

func styleSelected(value string) string {
	return lipgloss.NewStyle().Foreground(colors.text).Background(colors.selected).Render(value)
}
