//go:build !windows

package glcheck

import (
	"fmt"
	"os"
)

// Problem gives "" on macOS and Linux: their OpenGL is not checked.
func Problem() string { return "" }

// Alert writes the message to standard error (macOS and Linux have no message
// box without the window toolkit).
func Alert(title, msg string) { fmt.Fprintf(os.Stderr, "%s: %s\n", title, msg) }
