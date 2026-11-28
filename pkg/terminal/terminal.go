// Package terminal provides cross-platform terminal inspection, secret reading, and ANSI capability helpers.
package terminal

import (
	"os"
	"strings"

	"golang.org/x/term"
)

// ReadPassword reads a line of input from stdin without echoing characters.
func ReadPassword() ([]byte, error) {
	return term.ReadPassword(int(os.Stdin.Fd()))
}

// IsInputTerminal reports whether standard input is connected to an interactive terminal.
func IsInputTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// IsOutputTerminal reports whether standard output is connected to an interactive terminal.
func IsOutputTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

// IsTerminal reports whether both standard input and standard output are interactive terminals.
func IsTerminal() bool {
	return IsInputTerminal() && IsOutputTerminal()
}

// Size returns the terminal width and height on stdout, or (0, 0) if unavailable.
func Size() (int, int) {
	if !IsOutputTerminal() {
		return 0, 0
	}

	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return 0, 0
	}

	return w, h
}

// SupportsColor reports whether ANSI escape sequences should be emitted to stdout.
func SupportsColor() bool {
	if !IsOutputTerminal() {
		return false
	}

	if _, disabled := os.LookupEnv("NO_COLOR"); disabled {
		return false
	}

	termEnv := strings.TrimSpace(strings.ToLower(os.Getenv("TERM")))
	if termEnv == "" || termEnv == "dumb" {
		return false
	}

	return true
}
