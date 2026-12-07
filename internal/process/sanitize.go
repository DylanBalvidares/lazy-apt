package process

import (
	"regexp"
	"strings"
)

var ansiPattern = regexp.MustCompile(
	`\x1b\[[0-9;?]*[ -/]*[@-~]` + // CSI
		`|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)` + // OSC
		`|\x1b[()][A-Za-z0-9]` + // charset selection
		`|\x1b[@-Z\\-_]`, // other two-byte escapes
)

// Sanitize removes terminal control sequences before display.
func Sanitize(line string) string {
	clean := ansiPattern.ReplaceAllString(line, "")
	clean = strings.Map(func(r rune) rune {
		if r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, clean)
	return strings.TrimRight(clean, " ")
}
