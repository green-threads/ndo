//go:build !windows

package recipe

import (
	"os"
	"testing"
)

func TestQuoteArg(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", "''"},
		{"simple", "main.go", "'main.go'"},
		{"spaces", "hello world", "'hello world'"},
		{"embedded single quote", "it's", `'it'\''s'`},
		{"shell metacharacters", `$(rm -rf /); echo "hi"`, `'$(rm -rf /); echo "hi"'`},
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

func TestDefaultShell(t *testing.T) {
	got := DefaultShell()
	if len(got) != 2 || got[0] != "sh" || got[1] != "-c" {
		t.Fatalf("DefaultShell() = %v, want [sh -c]", got)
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
		{"echo '", true},
		{`echo "a" `, false},
		{`echo 'a"b' `, false},
		{`echo "it's `, true},
		{`echo \" `, false},
		{`echo \' `, false},
		{`echo "a\" `, true},
		{`echo 'a\' `, false},
		{`echo "$(cat `, false},
		{`echo "$(cat "`, true},
		{`echo "$(cat ") `, true},
		{`echo "$(cat "x")" `, false},
		{`echo "$(cat x)`, true},
		{"echo \"`cat ", false},
		{"echo \"`cat x` ", true},
		{"echo `cat ", false},
		{"echo `cat 'x' ", false},
		{`(cd "a b" && ls `, false},
		{"echo # it's a comment\necho ", false},
		{"echo a#b'c ", true},
	}
	for _, tt := range tests {
		if got := insideQuotes(tt.text); got != tt.want {
			t.Errorf("insideQuotes(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

// TestValueInCommandSubstitution checks that a placeholder inside $( )
// within double quotes, which CheckPlaceholders allows, is safe.
func TestValueInCommandSubstitution(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r := Recipe{Command: `{{program}} "$(printf %s {{x}})"`, Params: []string{"program", "x"}}
	for _, value := range []string{"fix a bug", `it's "quoted"`, "$(echo INJECTED) `echo INJECTED`", `a"; echo INJECTED; "`} {
		command, err := r.Bind([]string{self, value})
		if err != nil {
			t.Fatalf("Bind(%q) error: %v", value, err)
		}
		if got := receivedArgs(t, command); len(got) != 1 || got[0] != value {
			t.Errorf("value %q arrived as %q", value, got)
		}
	}
}
