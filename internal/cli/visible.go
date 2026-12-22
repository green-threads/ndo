package cli

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// visible returns s with control characters written as escapes such as
// \x1b and \r, so text from a recipe file can't move the cursor, change
// colours or overwrite what is already on screen. That matters most in
// `ndo list` and --dry-run, which people use to check a file they don't
// trust. Characters that change the reading direction (as in "Trojan
// Source") and invalid UTF-8 are escaped too. Characters in keep stay as
// they are.
func visible(s, keep string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case strings.ContainsRune(keep, r):
			b.WriteRune(r)
		case unicode.IsControl(r) || changesDirection(r):
			if r < 0x100 {
				fmt.Fprintf(&b, `\x%02x`, r)
			} else {
				fmt.Fprintf(&b, `\u%04x`, r)
			}
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// changesDirection reports whether r is a Unicode bidirectional control
// character, which can make text display in a different order than it
// runs.
func changesDirection(r rune) bool {
	switch {
	case r == 0x061c, r == 0x200e, r == 0x200f:
		return true
	case r >= 0x202a && r <= 0x202e:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}
