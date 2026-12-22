//go:build windows

package recipe

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestQuoteArg(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", `""`},
		{"simple", "main.go", "main.go"},
		{"spaces", "hello world", `"hello world"`},
		{"embedded double quotes", `say "hi"`, `"say \"hi\""`},
		{"special character between quotes", `x"&"y`, `"x\""&"\"y"`},
		{"backslash before a quote", `a\"b"`, `"a\\\"b\""`},
		{"trailing backslash, quoted", `C:\a b\`, `"C:\a b\\"`},
		{"trailing backslash, no quoting needed", `C:\a\`, `C:\a\`},
		{"ampersand", "a&b", `"a&b"`},
		{"percent at the end", "100%", `"100%"`},
		{"percent before a name", "%PATH%", `""%"PATH%"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := QuoteArg("", tt.input)
			if err != nil || got != tt.want {
				t.Fatalf("QuoteArg(%q) = %q, %v, want %q", tt.input, got, err, tt.want)
			}
		})
	}
}

// cmd reads parts of some recipes twice. Quoting that only survives one
// reading would let a value run commands there.
func TestArgsSurviveSecondReading(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// "forward" is a batch file that passes its arguments on, like npm.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "forward.cmd"), []byte(`@"`+self+`" %*`), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+";"+os.Getenv("PATH"))

	params := []string{"a", "b", "c", "d", "e"}
	args := []string{
		`fix "foo" bug`,
		"50% off",
		"& echo INJECTED &",
		`a" & echo INJECTED & "`,
		"%CMDCMDLINE:~-1%&echo INJECTED",
	}
	tests := []struct {
		name    string
		command string
	}{
		{"batch file", "forward {{a}} {{b}} {{c}} {{d}} {{e}}"},
		{"pipe", "forward {{a}} {{b}} {{c}} {{d}} {{e}} | findstr ."},
		{"for /f", `for /f "delims=" %i in ('forward {{a}} {{b}} {{c}} {{d}} {{e}}') do @echo %i`},
		{"call", "call forward {{a}} {{b}} {{c}} {{d}} {{e}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command, err := Recipe{Command: tt.command, Params: params}.Bind(args)
			if err != nil {
				t.Fatal(err)
			}
			if got := receivedArgs(t, command); !slices.Equal(got, args) {
				t.Fatalf("program received %q, want %q", got, args)
			}
		})
	}
}

// A program reads \" as a literal quote, so the backslash in `dir\{{file}}`
// must not end up right before an opening quote.
func TestValueAfterBackslash(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r := Recipe{Command: `{{program}} dir\{{file}} end`, Params: []string{"program", "file"}}
	command, err := r.Bind([]string{self, "my file.txt"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`dir\my file.txt`, "end"}
	if got := receivedArgs(t, command); !slices.Equal(got, want) {
		t.Fatalf("program received %q, want %q", got, want)
	}
}

func TestBindRejectsUnquotableValues(t *testing.T) {
	r := Recipe{Command: "echo {{x}} end", Params: []string{"x"}}
	tests := []struct {
		name string
		args []string
	}{
		{"LF in a param", []string{"a\nb"}},
		{"CRLF in a param", []string{"a\r\nb"}},
		{"LF in a leftover arg", []string{"ok", "a\nb"}},
		{"unpaired quote", []string{`5" screen`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := r.Bind(tt.args); err == nil {
				t.Fatalf("Bind(%q) = %q, want an error", tt.args, got)
			}
		})
	}
}

func TestDefaultShell(t *testing.T) {
	got := DefaultShell()
	if len(got) != 2 || got[0] != "cmd" || got[1] != "/C" {
		t.Fatalf("DefaultShell() = %v, want [cmd /C]", got)
	}
}

func TestInsideQuotes(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{"", false},
		{"echo ", false},
		{`echo "`, true},
		{`echo "a" `, false},
		{"echo '", false},
		{`echo ^" `, false},
		{`echo "^" `, false},
		{`echo "a^" "`, true},
		{`echo \"`, true},
	}
	for _, tt := range tests {
		if got := insideQuotes(tt.text); got != tt.want {
			t.Errorf("insideQuotes(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

// TestCurrentFolderProgramDoesNotRun checks that a recipe runs the program
// on PATH, not a same-named script that a cloned repo put in the current
// folder.
func TestCurrentFolderProgramDoesNotRun(t *testing.T) {
	// The variable may already be set where the tests run, which would
	// hide the problem.
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "")
	os.Unsetenv("NoDefaultCurrentDirectoryInExePath")

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hostname.bat"), []byte("@echo INJECTED\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	var stdout, stderr bytes.Buffer
	code, err := Execute(DefaultShell(), "hostname", nil, &stdout, &stderr)
	if err != nil || code != 0 {
		t.Fatalf("Execute = %d, %v; stderr: %s", code, err, &stderr)
	}
	if strings.Contains(stdout.String(), "INJECTED") {
		t.Fatalf("hostname.bat from the current folder ran: %q", &stdout)
	}

	stdout.Reset()
	if _, err := Execute(DefaultShell(), `.\hostname`, nil, &stdout, &stderr); err != nil || !strings.Contains(stdout.String(), "INJECTED") {
		t.Fatalf(`.\hostname should still run the script; got %q, %v`, &stdout, err)
	}
}
