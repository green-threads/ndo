//go:build !windows

package recipe

import (
	"os/exec"
	"strings"
)

// DefaultShell returns the argv prefix used to invoke a recipe's command
// when no shell is configured in settings.toml.
func DefaultShell() []string {
	return []string{"sh", "-c"}
}

// shellCommand builds the process that runs command through shell.
func shellCommand(shell []string, command string) *exec.Cmd {
	argv := append(append([]string{}, shell...), command)
	return exec.Command(argv[0], argv[1:]...)
}

// QuoteArg POSIX-single-quotes a value for safe interpolation into a
// `sh -c` command line. Single quotes suppress all shell metacharacter
// interpretation except the single quote itself, which is closed,
// escaped, and reopened.
//
// The text before the value and the error only matter for cmd.exe.
func QuoteArg(_, s string) (string, error) {
	if s == "" {
		return "''", nil
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'", nil
}

// insideQuotes reports whether the end of text is inside quotes for sh.
// A value quoted by QuoteArg there would lose its own quotes, so a
// placeholder at that point isn't safe.
//
// $( ), ( ) and backticks start a fresh level with no quotes, even inside
// double quotes, so "$(cat {{file}})" is fine. A # at the start of a word
// begins a comment, whose quotes don't count. Here-documents are not
// followed.
func insideQuotes(text string) bool {
	// Each level is 0 (no quotes: the start, or opened by "("), '`', '\''
	// or '"'. Closing one returns to the level around it.
	levels := []byte{0}
	for i := 0; i < len(text); i++ {
		top := &levels[len(levels)-1]
		c := text[i]
		switch *top {
		case '\'':
			if c == '\'' {
				levels = levels[:len(levels)-1]
			}
		case '"':
			switch c {
			case '\\':
				i++
			case '"':
				levels = levels[:len(levels)-1]
			case '`':
				levels = append(levels, '`')
			case '$':
				if i+1 < len(text) && text[i+1] == '(' {
					i++
					levels = append(levels, 0)
				}
			}
		default:
			switch c {
			case '\\':
				i++
			case '\'', '"':
				levels = append(levels, c)
			case '(':
				levels = append(levels, 0)
			case ')':
				if *top == 0 && len(levels) > 1 {
					levels = levels[:len(levels)-1]
				}
			case '`':
				if *top == '`' {
					levels = levels[:len(levels)-1]
				} else {
					levels = append(levels, '`')
				}
			case '#':
				if i == 0 || strings.IndexByte(" \t\n;&|()`", text[i-1]) >= 0 {
					for i < len(text) && text[i] != '\n' {
						i++
					}
				}
			}
		}
	}
	top := levels[len(levels)-1]
	return top == '\'' || top == '"'
}
