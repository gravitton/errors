// Package errorstest asserts the fields of an Error, returned, panicked with or attached as a
// cause, for tests. Fields are compared in any order, and a nil or an empty map asserts that there
// are none.
package errorstest

import (
	"maps"
	"strings"

	"github.com/gravitton/assert"
	"github.com/gravitton/errors"
)

// AssertFields asserts that err holds an Error, the first errors.As finds, whose fields are
// expected.
func AssertFields(t assert.Testing, err error, expected map[string]any, messages ...string) bool {
	t.Helper()

	var found *errors.Error
	if !assert.ErrorAs(t, err, &found, messages...) {
		return false
	}

	actual := maps.Collect(found.Fields())
	if len(expected) == 0 {
		return assert.Empty(t, actual, messages...)
	}

	return assert.Equal(t, actual, expected, messages...)
}

// AssertPanicsWith asserts that fn panics with an error matching expected under errors.Is, holding
// an Error with the given fields. It fails for a nil fn.
func AssertPanicsWith(t assert.Testing, fn func(), expected error, fields map[string]any, messages ...string) bool {
	t.Helper()

	var value any
	recording := fn
	if fn != nil {
		recording = func() {
			defer func() {
				if value = recover(); value != nil {
					panic(value)
				}
			}()
			fn()
		}
	}

	if !assert.PanicsWith(t, recording, expected, messages...) {
		return false
	}

	err, _ := value.(error)

	return AssertFields(t, err, fields, messages...)
}

// AssertCause asserts that err holds an Error, the first errors.As finds, with a cause matching
// expected under errors.Is, holding an Error with the given fields. Of several causes, the first
// that matches is asserted.
func AssertCause(t assert.Testing, err error, expected error, fields map[string]any, messages ...string) bool {
	t.Helper()

	var found *errors.Error
	if !assert.ErrorAs(t, err, &found, messages...) {
		return false
	}

	unwrapped := found.Unwrap()
	if len(unwrapped) < 2 {
		return assert.Fail(t, strings.Join(messages, "")+"Should have a cause")
	}

	cause := unwrapped[1]
	if !assert.ErrorIs(t, cause, expected, messages...) {
		return false
	}

	causes := []error{cause}
	if multi, ok := cause.(*errors.MultiError); ok {
		causes = multi.Unwrap()
	}

	for _, candidate := range causes {
		if errors.Is(candidate, expected) {
			return AssertFields(t, candidate, fields, messages...)
		}
	}

	return assert.Fail(t, strings.Join(messages, "")+"Should match one of the causes")
}
