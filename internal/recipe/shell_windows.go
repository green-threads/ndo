//go:build windows

package recipe

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode"
)

// DefaultShell returns the argv prefix used to invoke a recipe's command
// when no shell is configured in settings.toml.
func DefaultShell() []string {
	return []string{"cmd", "/C"}
}

// shellCommand builds the process that runs command. It assumes cmd.exe,
// like QuoteArg does.
//
// cmd gets a raw command line, because exec.Command would escape every
// quote in command as \", which cmd doesn't understand: a quoted value
// would then reach the program in pieces. /S makes cmd strip exactly the
// outer quotes added here and read the rest as if it had been typed.
// /V:OFF keeps ! plain text. It's the default, but the registry can change
// it.
//
// NoDefaultCurrentDirectoryInExePath stops cmd from looking for a program
// in the current folder before PATH. Otherwise a git.bat in a cloned repo
// would run instead of git, even from a central recipe. A script in the
// current folder now needs .\ in front of its name, as in PowerShell.
func shellCommand(shell []string, command string) *exec.Cmd {
	cmd := exec.Command(shell[0])
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: shell[0] + " /V:OFF /S " + strings.Join(shell[1:], " ") + ` "` + command + `"`,
	}
	cmd.Env = append(os.Environ(), "NoDefaultCurrentDirectoryInExePath=1")
	return cmd
}

// QuoteArg quotes s for a `cmd /C` command line, so that the program
// receives it as one unchanged argument. before is the command line up to
// s. A value that can't safely go through cmd is an error.
//
// Two readers have to agree on the result:
//   - cmd must be inside quotes at each of its special characters, or the
//     value could run commands. Every " switches cmd in or out.
//   - The program must be inside quotes at each space and tab, or the value
//     falls apart. It reads \" as a literal quote, not as a switch.
//
// So between a pair of quotes in the value, only one of them is inside. A
// plain " switches both, so one is added wherever the other has to be.
//
// cmd also expands %NAME% inside quotes, and %CMDCMDLINE:~-1% expands to a
// quote, which would end the quoting early. That's why a quote directly
// follows every %: it leaves no variable name for cmd to find.
//
// cmd reads parts of some recipes twice: the sides of a pipe, for /f, or
// what a batch file (npm, code) forwards. The usual escapes, ^ and
// %%cd:~,%, are gone by the second time, so the result uses neither.
func QuoteArg(before, s string) (string, error) {
	if strings.ContainsAny(s, "\r\n") {
		// cmd would silently drop the rest of the command.
		return "", errors.New("contains a line break, which cmd.exe can't pass to a command")
	}
	if strings.Count(s, `"`)%2 != 0 {
		// The two readers would disagree about the rest of the command.
		return "", errors.New(`contains an unpaired ", which can't safely go through cmd.exe`)
	}
	if s != "" && !strings.ContainsFunc(s, needsQuoting) {
		return s, nil
	}

	var b strings.Builder
	var inCmd, inProgram bool
	// Backslashes right before a quote are escapes to the program, so they
	// have to be doubled there.
	backslashes := len(before) - len(strings.TrimRight(before, `\`))
	switchBoth := func() {
		b.WriteString(strings.Repeat(`\`, backslashes) + `"`)
		backslashes = 0
		inCmd, inProgram = !inCmd, !inProgram
	}

	switchBoth()
	chars := strings.Split(s, "")
	for i, char := range chars {
		// A % at the very end gets the closing quote, any other an added
		// one. That needs the program outside: inside, it reads "" as a
		// literal quote if the next character needs another switch.
		addQuote := char == "%" && i < len(chars)-1

		switch {
		case char == " " || char == "\t" || char == `"`:
			if !inProgram {
				switchBoth()
			}
		case addQuote:
			if inProgram {
				switchBoth()
			}
		case strings.ContainsFunc(char, needsQuoting):
			if !inCmd {
				switchBoth()
			}
		}

		switch char {
		case `"`:
			b.WriteString(strings.Repeat(`\`, backslashes) + `\"`)
			backslashes = 0
			inCmd = !inCmd
		case `\`:
			b.WriteString(char)
			backslashes++
		default:
			b.WriteString(char)
			backslashes = 0
		}
		if addQuote {
			switchBoth()
		}
	}
	switchBoth()
	return b.String(), nil
}

// needsQuoting reports whether r separates arguments or has a special
// meaning for cmd outside quotes.
func needsQuoting(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`"%&(),;<=>^|`, r)
}

// insideQuotes reports whether the end of text is inside quotes for cmd.
// QuoteArg starts by switching cmd into quotes, so there it would switch
// cmd out instead, and the value could run commands.
//
// Every " switches, except one escaped by ^ outside quotes.
func insideQuotes(text string) bool {
	in := false
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '^':
			if !in {
				i++
			}
		case '"':
			in = !in
		}
	}
	return in
}
