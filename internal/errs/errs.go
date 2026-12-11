// Package errs defines errors that carry an exit code class and a hint
// telling the user how to fix the problem.
package errs

import (
	"errors"
	"fmt"
)

// Code is the process exit code for a class of error.
type Code int

const (
	Usage    Code = 1 // wrong arguments or configuration
	NotFound Code = 2 // the thing does not exist
	State    Code = 3 // the thing is not in a state that allows the operation
	Policy   Code = 4 // refused by policy
)

// Error is an error with an exit code and a one-line hint.
type Error struct {
	Code Code
	Msg  string
	Hint string
}

func (e *Error) Error() string { return e.Msg }

// New builds an Error.
func New(code Code, hint, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...), Hint: hint}
}

// CodeOf returns the exit code for err. Errors without a class are internal
// failures and map to 1.
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return Usage
}

// HintOf returns the hint for err, if any.
func HintOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Hint
	}
	return ""
}
