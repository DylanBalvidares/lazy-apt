package tui

import (
	"github.com/charmbracelet/lipgloss"
	"lazy-apt/internal/domain"
)

type themeColors struct {
	accent   lipgloss.AdaptiveColor
	apt      lipgloss.AdaptiveColor
	snap     lipgloss.AdaptiveColor
	flatpak  lipgloss.AdaptiveColor
	success  lipgloss.AdaptiveColor
	warning  lipgloss.AdaptiveColor
	danger   lipgloss.AdaptiveColor
	text     lipgloss.AdaptiveColor
	muted    lipgloss.AdaptiveColor
	border   lipgloss.AdaptiveColor
	selected lipgloss.AdaptiveColor
}

var colors = themeColors{
	accent:   lipgloss.AdaptiveColor{Light: "#0969DA", Dark: "#58A6FF"},
	apt:      lipgloss.AdaptiveColor{Light: "#0969DA", Dark: "#58A6FF"},
	snap:     lipgloss.AdaptiveColor{Light: "#B35900", Dark: "#E3873B"},
	flatpak:  lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#39C5B0"},
	success:  lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#3FB950"},
	warning:  lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#D29922"},
	danger:   lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#F85149"},
	text:     lipgloss.AdaptiveColor{Light: "#1F2328", Dark: "#E6EDF3"},
	muted:    lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#8B949E"},
	border:   lipgloss.AdaptiveColor{Light: "#D0D7DE", Dark: "#30363D"},
	selected: lipgloss.AdaptiveColor{Light: "#CFE8FF", Dark: "#1F3A5F"},
}

func sourceColor(source domain.Source) lipgloss.AdaptiveColor {
	switch source {
	case domain.SourceAPT:
		return colors.apt
	case domain.SourceSnap:
		return colors.snap
	case domain.SourceFlatpak:
		return colors.flatpak
	default:
		return colors.muted
	}
}

func styleSource(source domain.Source, value string) string {
	return lipgloss.NewStyle().Foreground(sourceColor(source)).Render(value)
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

func styleSuccess(value string) string {
	return lipgloss.NewStyle().Foreground(colors.success).Render(value)
}

func styleWarning(value string) string {
	return lipgloss.NewStyle().Foreground(colors.warning).Render(value)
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
