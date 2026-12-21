// Package shell writes text for a shell to read.
package shell

import "strings"

// Quote quotes s as one word of a sh command.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
