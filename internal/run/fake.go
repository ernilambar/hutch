package run

import (
	"context"
	"fmt"
	"strings"
)

// Key returns the lookup key for a command in a Fake.
func Key(name string, args ...string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}

// Fake is a Runner that returns recorded results instead of starting
// processes. Tests map recorded command output to Key results.
type Fake struct {
	// Responses maps Key results to recorded outcomes.
	Responses map[string]Result
	// Calls records the Key of every command run, in order.
	Calls []string
}

var _ Runner = (*Fake)(nil)

// Run returns the recorded result for the command, enforcing the same
// allowlist as Exec.
func (f *Fake) Run(_ context.Context, _, name string, args ...string) (Result, error) {
	if err := check(name, args); err != nil {
		return Result{}, err
	}
	key := Key(name, args...)
	f.Calls = append(f.Calls, key)
	result, ok := f.Responses[key]
	if !ok {
		return Result{}, fmt.Errorf("fake runner: no response for %q", key)
	}
	return result, nil
}
