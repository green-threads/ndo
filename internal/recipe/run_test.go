package recipe

import (
	"bytes"
	"encoding/json"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// printArgsEnv turns this test binary into a program that prints its own
// arguments, so a test can see exactly what a recipe's program receives.
const printArgsEnv = "NDO_TEST_PRINT_ARGS"

func TestMain(m *testing.M) {
	if os.Getenv(printArgsEnv) == "" {
		os.Exit(m.Run())
	}
	if err := json.NewEncoder(os.Stdout).Encode(os.Args[1:]); err != nil {
		os.Exit(1)
	}
}

// receivedArgs runs command and returns the arguments this test binary gets
// from it. Any other output, such as that of an injected command, fails.
func receivedArgs(t *testing.T, command string) []string {
	t.Helper()
	t.Setenv(printArgsEnv, "1")

	var stdout, stderr bytes.Buffer
	code, err := Execute(DefaultShell(), command, nil, &stdout, &stderr)
	if err != nil || code != 0 {
		t.Fatalf("Execute(%q) = %d, %v; stderr: %s", command, code, err, &stderr)
	}
	var got []string
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("output %q is not just the arguments: %v", &stdout, err)
	}
	return got
}

// TestArgsReachProgramUnchanged runs real commands. Comparing QuoteArg's
// output with an expected string isn't enough: that passed while arguments
// with spaces still reached programs in pieces on Windows.
func TestArgsReachProgramUnchanged(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		value string
	}{
		{"plain", "main.go"},
		{"empty", ""},
		{"spaces", "fix a bug"},
		{"tab", "a\tb"},
		{"non-breaking space", "a\u00a0b"},
		{"unicode", "héllo 日本"},
		{"single quote", "it's"},
		{"double quotes", `fix "foo" bug`},
		{"double quotes around special characters", `{"url": "http://x/?a=1&b=2"}`},
		{"trailing backslash", `C:\Program Files\`},
		{"backslashes before a quote", `a\\"b c\"`},
		{"cmd metacharacters", `a&b|c<d>e^f`},
		{"cmd separators", "(a),b;c=d"},
		{"percent", "100% done"},
		{"variables", "%PATH% !PATH! $PATH"},
		{"command after a closing quote", `a" & echo INJECTED & "`},
		{"command after a quote from a variable", "%CMDCMDLINE:~-1%&echo INJECTED"},
		{"command substitution", "$(echo INJECTED) `echo INJECTED`"},
	}
	if runtime.GOOS != "windows" {
		tests = append(tests, struct{ name, value string }{"line break", "a\nb"})
	}

	r := Recipe{Command: `{{program}} "from the recipe" {{x}} end`, Params: []string{"program", "x"}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Passed twice: once for {{x}}, once as a leftover arg.
			command, err := r.Bind([]string{self, tt.value, tt.value})
			if err != nil {
				t.Fatalf("Bind() error: %v", err)
			}
			want := []string{"from the recipe", tt.value, "end", tt.value}
			if got := receivedArgs(t, command); !slices.Equal(got, want) {
				t.Fatalf("program received %q, want %q", got, want)
			}
		})
	}
}

func TestExecuteExitCode(t *testing.T) {
	shell := DefaultShell()

	code, err := Execute(shell, "exit 0", nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	code, err = Execute(shell, "exit 3", nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 3 {
		t.Fatalf("exit code = %d, want 3", code)
	}
}

func TestExecuteStdoutCapture(t *testing.T) {
	var stdout bytes.Buffer
	_, err := Execute(DefaultShell(), "echo hello", nil, &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "hello" {
		t.Fatalf("stdout = %q, want %q", got, "hello")
	}
}
