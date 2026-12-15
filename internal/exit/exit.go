// Package exit defines the process exit codes and the error type that carries them.
package exit

import (
	"errors"
	"fmt"
)

// Exit codes.
const (
	OK      = 0 // success
	Usage   = 1 // invalid arguments, ref or local state
	Env     = 2 // missing, outdated or unauthenticated gh/git
	Closed  = 3 // PR is merged or closed
	NoClone = 4 // no local clone found for the repository
	Failure = 5 // unexpected gh/git failure
)

// Error is an error with an associated exit code.
type Error struct {
	Code   int
	Err    error
	NoHint bool
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// Errorf returns an *Error with the given code and formatted message.
func Errorf(code int, format string, a ...any) *Error {
	return &Error{Code: code, Err: fmt.Errorf(format, a...)}
}

// Wrap attaches code to err.
func Wrap(code int, err error) *Error {
	return &Error{Code: code, Err: err}
}

// NoHintErrorf returns an error with code that suppresses the CLI help hint.
func NoHintErrorf(code int, format string, a ...any) *Error {
	return &Error{Code: code, Err: fmt.Errorf(format, a...), NoHint: true}
}

// WrapNoHint attaches code to err and suppresses the CLI help hint.
func WrapNoHint(code int, err error) *Error {
	return &Error{Code: code, Err: err, NoHint: true}
}

// SuppressHint reports whether err asks the CLI not to print its help hint.
func SuppressHint(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.NoHint
}

// Code returns the exit code for err: OK for nil, the carried code for an
// *Error, and Usage for any other error.
func Code(err error) int {
	if err == nil {
		return OK
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return Usage
}
