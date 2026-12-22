package recipe

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Recipe is a named, shell-executable command with optional parameters.
//
// Depends names other recipes to run first — see ResolveDependencies in
// deps.go for ordering, dedup, and cycle-detection rules. Recipes used
// purely as dependencies (never invoked directly) can't declare required
// Params, since dependencies never receive CLI arguments.
type Recipe struct {
	Command     string   `toml:"command"`
	Params      []string `toml:"params,omitempty"`
	Depends     []string `toml:"depends,omitempty"`
	Description string   `toml:"description,omitempty"`
}

var tokenPattern = regexp.MustCompile(`\{\{\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*(\|\s*raw)?\s*\}\}`)

// Bind resolves positional args against the recipe's declared params and
// interpolates them into Command, producing the final shell command line.
//
// Missing required params are a hard error (never silently rendered
// empty), and so is a value the shell can't take as one argument or a
// placeholder inside quotes (see CheckPlaceholders). Args
// beyond the declared params are appended raw (quoted) to the end of the
// command, covering ad-hoc passthrough like `ndo test -- -run TestFoo`.
func (r Recipe) Bind(args []string) (string, error) {
	if err := CheckPlaceholders(r.Command); err != nil {
		return "", err
	}

	bound := make(map[string]string, len(r.Params))
	for i, name := range r.Params {
		if i >= len(args) {
			return "", fmt.Errorf("missing required argument: %s", name)
		}
		bound[name] = args[i]
	}

	var b strings.Builder
	end := 0 // of the last token
	for _, m := range tokenPattern.FindAllStringSubmatchIndex(r.Command, -1) {
		b.WriteString(r.Command[end:m[0]])
		end = m[1]
		name, raw := r.Command[m[2]:m[3]], m[4] >= 0

		value, ok := bound[name]
		if !ok {
			return "", fmt.Errorf("recipe references undeclared parameter: %s", name)
		}
		if !raw {
			var err error
			if value, err = QuoteArg(b.String(), value); err != nil {
				return "", fmt.Errorf("argument %s: %w", name, err)
			}
		}
		b.WriteString(value)
	}
	b.WriteString(r.Command[end:])

	extra := args[len(r.Params):]
	if len(extra) > 0 && insideQuotes(r.Command) {
		return "", errors.New("the recipe ends inside quotes, so extra arguments can't be added to it safely")
	}
	for _, arg := range extra {
		b.WriteString(" ")
		quoted, err := QuoteArg(b.String(), arg)
		if err != nil {
			return "", fmt.Errorf("argument %q: %w", arg, err)
		}
		b.WriteString(quoted)
	}

	return b.String(), nil
}

// CheckPlaceholders returns an error for the first {{param}} in command
// that sits inside quotes, as in "{{file}}". The value's own quotes would
// close the recipe's quotes instead, so a value could run commands. ndo
// quotes every value itself, so the recipe's quotes aren't needed.
// {{param|raw}} is left alone: it is inserted as written anyway.
func CheckPlaceholders(command string) error {
	for _, m := range tokenPattern.FindAllStringSubmatchIndex(command, -1) {
		if m[4] < 0 && insideQuotes(command[:m[0]]) {
			name := command[m[2]:m[3]]
			return fmt.Errorf("{{%s}} is inside quotes in the recipe; remove the quotes around it, because ndo quotes the value itself", name)
		}
	}
	return nil
}
