//go:build !windows

package terminal

// PrepareConsole ensures the terminal is ready for ANSI output when supported.
func PrepareConsole() bool {
	return SupportsColor()
}

// ClearScreen returns the ANSI sequence to clear the terminal viewport and scrollback.
func ClearScreen() string {
	return "\033[H\033[2J"
}
