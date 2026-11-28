package terminal

import (
	"testing"
)

func TestSupportsColor(t *testing.T) {
	t.Run("NO_COLOR disables color", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		t.Setenv("TERM", "xterm-256color")

		if SupportsColor() {
			t.Fatal("expected SupportsColor() = false when NO_COLOR is set")
		}
	})

	t.Run("TERM=dumb disables color", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		t.Setenv("TERM", "dumb")

		if SupportsColor() {
			t.Fatal("expected SupportsColor() = false when TERM=dumb")
		}
	})
}

func TestClearScreen(t *testing.T) {
	t.Parallel()

	// ClearScreen returns either an ANSI escape sequence or empty string (e.g. non-VT Windows).
	seq := ClearScreen()
	if seq != "" && seq != "\033[H\033[2J" {
		t.Fatalf("unexpected ClearScreen sequence: %q", seq)
	}
}
