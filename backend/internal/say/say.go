// Package say marks errors that are worded for the person using the app. Any
// other error is for the server's log: it can name hosts, keys, accounts and
// files, so people get a plain sentence instead.
package say

import (
	"errors"
	"fmt"
)

type plain struct{ error }

func (p plain) Unwrap() error { return p.error }

// Errorf is fmt.Errorf for a sentence a person will read.
func Errorf(format string, args ...any) error { return plain{fmt.Errorf(format, args...)} }

// Words returns what an error may say to a person, or otherwise.
func Words(err error, otherwise string) string {
	var p plain
	if errors.As(err, &p) {
		return p.Error()
	}
	return otherwise
}
