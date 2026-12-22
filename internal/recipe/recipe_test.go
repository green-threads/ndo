package recipe

import (
	"strings"
	"testing"
)

// quote is QuoteArg for a value that needs no context and can't fail.
func quote(s string) string {
	quoted, err := QuoteArg("", s)
	if err != nil {
		panic(err)
	}
	return quoted
}

func TestRecipeBind(t *testing.T) {
	tests := []struct {
		name    string
		recipe  Recipe
		args    []string
		want    func() string
		wantErr bool
	}{
		{
			name:   "exact param count",
			recipe: Recipe{Command: "code {{file}}", Params: []string{"file"}},
			args:   []string{"main.go"},
			want:   func() string { return "code " + quote("main.go") },
		},
		{
			name:    "missing required param is hard error",
			recipe:  Recipe{Command: "code {{file}}", Params: []string{"file"}},
			args:    []string{},
			wantErr: true,
		},
		{
			name:   "leftover args passed through raw, quoted",
			recipe: Recipe{Command: "go test ./...", Params: []string{}},
			args:   []string{"-run", "TestFoo"},
			want: func() string {
				return "go test ./... " + quote("-run") + " " + quote("TestFoo")
			},
		},
		{
			name:   "value with spaces gets quoted",
			recipe: Recipe{Command: "echo {{msg}}", Params: []string{"msg"}},
			args:   []string{"hello world"},
			want:   func() string { return "echo " + quote("hello world") },
		},
		{
			name:   "raw escape hatch skips quoting",
			recipe: Recipe{Command: "echo {{msg|raw}}", Params: []string{"msg"}},
			args:   []string{"hello world"},
			want:   func() string { return "echo hello world" },
		},
		{
			// Regression case: whitespace was tolerated right inside "{{"
			// and "}}" but not around "|raw" itself, so this token failed
			// to match the pattern at all and was silently left as literal
			// text in the command instead of erroring or interpolating.
			name:   "raw escape hatch tolerates whitespace around the pipe",
			recipe: Recipe{Command: "echo {{msg |raw}}", Params: []string{"msg"}},
			args:   []string{"hello world"},
			want:   func() string { return "echo hello world" },
		},
		{
			name:   "raw escape hatch tolerates whitespace after the pipe",
			recipe: Recipe{Command: "echo {{msg| raw}}", Params: []string{"msg"}},
			args:   []string{"hello world"},
			want:   func() string { return "echo hello world" },
		},
		{
			name:   "empty params recipe with no args",
			recipe: Recipe{Command: "go test ./...", Params: []string{}},
			args:   []string{},
			want:   func() string { return "go test ./..." },
		},
		{
			name:    "undeclared parameter referenced in command",
			recipe:  Recipe{Command: "echo {{oops}}", Params: []string{}},
			args:    []string{},
			wantErr: true,
		},
		{
			name:   "value with quote-significant character is escaped safely",
			recipe: Recipe{Command: "echo {{msg}}", Params: []string{"msg"}},
			args:   []string{`it's "quoted"`},
			want:   func() string { return "echo " + quote(`it's "quoted"`) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.recipe.Bind(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Bind() = %q, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Bind() unexpected error: %v", err)
			}
			if want := tt.want(); got != want {
				t.Fatalf("Bind() = %q, want %q", got, want)
			}
		})
	}
}

func TestBindRejectsQuotedPlaceholders(t *testing.T) {
	tests := []struct {
		name    string
		recipe  Recipe
		args    []string
		wantErr string
	}{
		{"double quotes", Recipe{Command: `git commit -m "{{msg}}"`, Params: []string{"msg"}}, []string{"fix"}, "{{msg}} is inside quotes"},
		{"text in the quotes too", Recipe{Command: `echo "note: {{msg}} done"`, Params: []string{"msg"}}, []string{"fix"}, "{{msg}} is inside quotes"},
		{"second of two", Recipe{Command: `echo {{a}} "{{msg}}"`, Params: []string{"a", "msg"}}, []string{"x", "fix"}, "{{msg}} is inside quotes"},
		{"extra args after an open quote", Recipe{Command: `echo "{{a|raw}}`, Params: []string{"a"}}, []string{"x", "extra"}, "ends inside quotes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.recipe.Bind(tt.args)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Bind() = %q, %v, want error containing %q", got, err, tt.wantErr)
			}
		})
	}
}

func TestBindAllowsUnquotedAndRawPlaceholders(t *testing.T) {
	for _, command := range []string{
		`git commit -m {{msg}}`,
		`echo "done:" {{msg}} "!"`,
		`echo "{{msg|raw}}"`,
	} {
		r := Recipe{Command: command, Params: []string{"msg"}}
		if _, err := r.Bind([]string{"fix"}); err != nil {
			t.Errorf("Bind() for %q: %v", command, err)
		}
	}
}
