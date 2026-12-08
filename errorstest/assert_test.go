package errorstest_test

import (
	"fmt"
	"io"
	"testing"

	"github.com/gravitton/assert"
	"github.com/gravitton/errors"
	. "github.com/gravitton/errors/errorstest"
)

func TestAssertFields(t *testing.T) {
	t.Run("passes the fields, in any order", func(t *testing.T) {
		recorder := &recorder{}
		err := errors.Wrap(io.EOF).WithField("a", 1).WithField("b", "two")

		assert.True(t, AssertFields(recorder, err, map[string]any{"b": "two", "a": 1}))
		assert.Empty(t, recorder.failures)
	})
	t.Run("passes no fields as an empty map", func(t *testing.T) {
		recorder := &recorder{}

		assert.True(t, AssertFields(recorder, errors.Wrap(io.EOF), map[string]any{}))
		assert.Empty(t, recorder.failures)
	})
	t.Run("passes no fields as a nil map", func(t *testing.T) {
		recorder := &recorder{}

		assert.True(t, AssertFields(recorder, errors.Wrap(io.EOF), nil))
		assert.Empty(t, recorder.failures)
	})
	t.Run("passes the fields of the first Error errors.As finds", func(t *testing.T) {
		recorder := &recorder{}
		err := fmt.Errorf("load: %w", errors.Wrap(io.EOF).WithField("a", 1))

		assert.True(t, AssertFields(recorder, err, map[string]any{"a": 1}))
		assert.Empty(t, recorder.failures)
	})
	t.Run("fails other fields", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertFields(recorder, errors.Wrap(io.EOF).WithField("a", 1), map[string]any{"a": 2}))
		assertFailure(t, recorder, "Should be equal")
	})
	t.Run("fails fields where none are expected", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertFields(recorder, errors.Wrap(io.EOF).WithField("a", 1), nil))
		assertFailure(t, recorder, "Should be empty")
	})
	t.Run("fails an error that holds no Error", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertFields(recorder, io.EOF, nil))
		assertFailure(t, recorder, "Should be assignable to target")
	})
	t.Run("opens the failure with the messages", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertFields(recorder, io.EOF, nil, "load: "))
		assertFailure(t, recorder, "load: Should be assignable to target")
	})
}

func TestAssertPanicsWith(t *testing.T) {
	t.Run("passes a panic of the error with the fields", func(t *testing.T) {
		recorder := &recorder{}

		assert.True(t, AssertPanicsWith(recorder, func() {
			panic(errors.Wrap(io.EOF).WithField("a", 1))
		}, io.EOF, map[string]any{"a": 1}))
		assert.Empty(t, recorder.failures)
	})
	t.Run("fails other fields", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, func() {
			panic(errors.Wrap(io.EOF).WithField("a", 1))
		}, io.EOF, map[string]any{"a": 2}))
		assertFailure(t, recorder, "Should be equal")
	})
	t.Run("fails another error", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, func() {
			panic(errors.Wrap(io.ErrUnexpectedEOF))
		}, io.EOF, nil))
		assertFailure(t, recorder, "Should panic with value")
	})
	t.Run("fails a panic of an error that holds no Error", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, func() {
			panic(io.EOF)
		}, io.EOF, nil))
		assertFailure(t, recorder, "Should be assignable to target")
	})
	t.Run("fails a panic of no error", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, func() {
			panic("text")
		}, io.EOF, nil))
		assertFailure(t, recorder, "Should panic with value")
	})
	t.Run("fails a panic of nil", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, func() {
			panic(nil)
		}, io.EOF, nil))
		assertFailure(t, recorder, "Should panic with value")
	})
	t.Run("fails no panic", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, func() {
		}, io.EOF, nil))
		assertFailure(t, recorder, "Should panic")
	})
	t.Run("fails a nil function", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, nil, io.EOF, nil))
		assertFailure(t, recorder, "Should be non-nil function")
	})
	t.Run("opens the failure with the messages", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertPanicsWith(recorder, func() {
		}, io.EOF, nil, "load: "))
		assertFailure(t, recorder, "load: Should panic")
	})
}

func TestAssertCause(t *testing.T) {
	t.Run("passes a cause with the fields", func(t *testing.T) {
		recorder := &recorder{}
		err := errors.Wrap(io.EOF).WithCause(errors.Wrap(io.ErrUnexpectedEOF).WithField("a", 1))

		assert.True(t, AssertCause(recorder, err, io.ErrUnexpectedEOF, map[string]any{"a": 1}))
		assert.Empty(t, recorder.failures)
	})
	t.Run("passes the first of several causes that matches", func(t *testing.T) {
		recorder := &recorder{}
		err := errors.Wrap(io.EOF).
			WithCause(errors.Wrap(io.ErrClosedPipe).WithField("a", 1)).
			WithCause(errors.Wrap(io.ErrUnexpectedEOF).WithField("b", 2))

		assert.True(t, AssertCause(recorder, err, io.ErrUnexpectedEOF, map[string]any{"b": 2}))
		assert.Empty(t, recorder.failures)
	})
	t.Run("passes the cause of the first Error errors.As finds", func(t *testing.T) {
		recorder := &recorder{}
		err := fmt.Errorf("load: %w", errors.Wrap(io.EOF).WithCause(errors.Wrap(io.ErrUnexpectedEOF).WithField("a", 1)))

		assert.True(t, AssertCause(recorder, err, io.ErrUnexpectedEOF, map[string]any{"a": 1}))
		assert.Empty(t, recorder.failures)
	})
	t.Run("fails other fields", func(t *testing.T) {
		recorder := &recorder{}
		err := errors.Wrap(io.EOF).WithCause(errors.Wrap(io.ErrUnexpectedEOF).WithField("a", 1))

		assert.False(t, AssertCause(recorder, err, io.ErrUnexpectedEOF, map[string]any{"a": 2}))
		assertFailure(t, recorder, "Should be equal")
	})
	t.Run("fails the collection of causes", func(t *testing.T) {
		recorder := &recorder{}
		err := errors.Wrap(io.EOF).WithCause(io.ErrClosedPipe).WithCause(io.ErrUnexpectedEOF)

		assert.False(t, AssertCause(recorder, err, err.Unwrap()[1], nil))
		assertFailure(t, recorder, "Should match one of the causes")
	})
	t.Run("fails another cause", func(t *testing.T) {
		recorder := &recorder{}
		err := errors.Wrap(io.EOF).WithCause(io.ErrClosedPipe)

		assert.False(t, AssertCause(recorder, err, io.ErrUnexpectedEOF, nil))
		assertFailure(t, recorder, "Should match error")
	})
	t.Run("fails the underlying error", func(t *testing.T) {
		recorder := &recorder{}
		err := errors.Wrap(io.EOF).WithCause(io.ErrClosedPipe)

		assert.False(t, AssertCause(recorder, err, io.EOF, nil))
		assertFailure(t, recorder, "Should match error")
	})
	t.Run("fails no cause", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertCause(recorder, errors.Wrap(io.EOF), io.EOF, nil))
		assertFailure(t, recorder, "Should have a cause")
	})
	t.Run("fails an error that holds no Error", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertCause(recorder, io.EOF, io.EOF, nil))
		assertFailure(t, recorder, "Should be assignable to target")
	})
	t.Run("opens the failure with the messages", func(t *testing.T) {
		recorder := &recorder{}

		assert.False(t, AssertCause(recorder, errors.Wrap(io.EOF), io.EOF, nil, "load: "))
		assertFailure(t, recorder, "load: Should have a cause")
	})
}

func ExampleAssertFields() {
	recorder := &recorder{}
	err := errors.Wrap(io.EOF).WithField("id", 42).WithField("table", "users")

	fmt.Println(AssertFields(recorder, err, map[string]any{"table": "users", "id": 42}))
	// Output: true
}

func ExampleAssertPanicsWith() {
	recorder := &recorder{}

	fmt.Println(AssertPanicsWith(recorder, func() {
		panic(errors.Wrap(io.EOF).WithField("id", -1))
	}, io.EOF, map[string]any{"id": -1}))
	// Output: true
}

func ExampleAssertCause() {
	recorder := &recorder{}
	err := errors.Wrap(io.ErrUnexpectedEOF).WithCause(errors.Wrap(io.EOF).WithField("offset", 0))

	fmt.Println(AssertCause(recorder, err, io.EOF, map[string]any{"offset": 0}))
	// Output: true
}

func assertFailure(t *testing.T, recorder *recorder, reason string) {
	t.Helper()

	if assert.Length(t, recorder.failures, 1) {
		assert.HasPrefix(t, recorder.failures[0], reason)
	}
}

type recorder struct {
	failures []string
}

func (r *recorder) Helper() {
}

func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}
