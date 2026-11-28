// Package tui provides the full-screen Bubble Tea terminal interface for fediscord.
package tui

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type theme struct {
	mono bool

	title        lipgloss.Style
	subtitle     lipgloss.Style
	muted        lipgloss.Style
	accent       lipgloss.Style
	success      lipgloss.Style
	warning      lipgloss.Style
	err          lipgloss.Style
	divider      lipgloss.Style
	headerBox    lipgloss.Style
	panel        lipgloss.Style
	dangerPanel  lipgloss.Style
	inputBox     lipgloss.Style
	selectedItem lipgloss.Style
	normalItem   lipgloss.Style
	footer       lipgloss.Style
	urlBox       lipgloss.Style
}

func newTheme(forceMono bool) theme {
	mono := forceMono || isNoColorEnv()

	if mono {
		return theme{
			mono:         true,
			title:        lipgloss.NewStyle().Bold(true),
			subtitle:     lipgloss.NewStyle(),
			muted:        lipgloss.NewStyle().Faint(true),
			accent:       lipgloss.NewStyle().Bold(true),
			success:      lipgloss.NewStyle().Bold(true),
			warning:      lipgloss.NewStyle().Bold(true),
			err:          lipgloss.NewStyle().Bold(true),
			divider:      lipgloss.NewStyle().Faint(true),
			headerBox:    lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 2),
			panel:        lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 2),
			dangerPanel:  lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).Padding(0, 2),
			inputBox:     lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1),
			selectedItem: lipgloss.NewStyle().Bold(true).Reverse(true),
			normalItem:   lipgloss.NewStyle(),
			footer:       lipgloss.NewStyle().Faint(true),
			urlBox:       lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1),
		}
	}

	accentColor := lipgloss.AdaptiveColor{Light: "#0B6E99", Dark: "#56D4DD"}
	successColor := lipgloss.AdaptiveColor{Light: "#1E7F3E", Dark: "#5CE08A"}
	warningColor := lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#F2CC60"}
	errorColor := lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#FF7B72"}
	mutedColor := lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#8B949E"}
	borderColor := lipgloss.AdaptiveColor{Light: "#D0D7DE", Dark: "#30363D"}

	return theme{
		mono:         false,
		title:        lipgloss.NewStyle().Bold(true).Foreground(accentColor),
		subtitle:     lipgloss.NewStyle().Foreground(mutedColor),
		muted:        lipgloss.NewStyle().Foreground(mutedColor),
		accent:       lipgloss.NewStyle().Bold(true).Foreground(accentColor),
		success:      lipgloss.NewStyle().Bold(true).Foreground(successColor),
		warning:      lipgloss.NewStyle().Bold(true).Foreground(warningColor),
		err:          lipgloss.NewStyle().Bold(true).Foreground(errorColor),
		divider:      lipgloss.NewStyle().Foreground(borderColor),
		headerBox:    lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(borderColor).Padding(0, 2),
		panel:        lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accentColor).Padding(0, 2),
		dangerPanel:  lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(errorColor).Padding(0, 2),
		inputBox:     lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(borderColor).Padding(0, 1),
		selectedItem: lipgloss.NewStyle().Bold(true).Foreground(accentColor),
		normalItem:   lipgloss.NewStyle(),
		footer:       lipgloss.NewStyle().Foreground(mutedColor),
		urlBox:       lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(successColor).Padding(0, 1),
	}
}

func isNoColorEnv() bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return true
	}

	termEnv := strings.TrimSpace(strings.ToLower(os.Getenv("TERM")))
	return termEnv == "dumb"
}
