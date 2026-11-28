//go:build windows

package terminal

import (
	"os"

	"golang.org/x/sys/windows"
)

// PrepareConsole enables Windows Virtual Terminal Processing on stdout when attached to a console.
func PrepareConsole() bool {
	if !IsOutputTerminal() {
		return false
	}

	handle := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return false
	}

	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return true
	}

	if err := windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return false
	}

	return true
}

// ClearScreen returns the ANSI sequence to clear the terminal viewport when VT processing is enabled.
func ClearScreen() string {
	if !PrepareConsole() {
		return ""
	}

	return "\033[H\033[2J"
}
