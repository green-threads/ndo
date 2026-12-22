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
