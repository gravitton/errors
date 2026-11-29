package errors_test

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gravitton/assert"
	. "github.com/gravitton/errors"
)

func TestError(t *testing.T) {
	t.Run("zero value is an empty error", func(t *testing.T) {
		var err Error

		assert.Equal(t, err.Error(), "<nil>")
		assert.Equal(t, fmt.Sprintf("%+v", &err), "<nil>")
		assert.Equal(t, fmt.Sprintf("%#v", &err), "&errors.Error{}")
		assert.Empty(t, fieldsOf(&err))
		assert.Empty(t, err.StackTrace())
		assert.Empty(t, err.Unwrap())
	})
	t.Run("zero value derives", func(t *testing.T) {
		var err Error

		assert.Equal(t, fieldsOf(err.WithField("a", 1)), []string{"a=1"})
		assert.Empty(t, err.WithField("a", 1).StackTrace())
		assert.Equal(t, fmt.Sprintf("%#v", err.WithField("a", 1)), `&errors.Error{fields:errors.fieldList{errors.field{key:"a", value:1}}}`)
	})
	t.Run("nil receiver is readable", func(t *testing.T) {
		var err *Error

		assert.Equal(t, err.Error(), "<nil>")
		assert.Equal(t, fmt.Sprintf("%v|%+v|%#v", err, err, err), "<nil>|<nil>|(*errors.Error)(nil)")
		assert.Empty(t, err.Unwrap())
		assert.Empty(t, fieldsOf(err))
		assert.Empty(t, err.StackTrace())
		assert.Empty(t, slices.Collect(err.Frames()))
		assert.Equal(t, logged(err), "err=<nil>")
		assert.NotErrorIs(t, err, io.EOF)
		assert.NotErrorIs(t, err, New("test"))
	})
	t.Run("nil receiver panics when built on", func(t *testing.T) {
		var err *Error

		assert.Panics(t, func() {
			err.WithField("a", 1)
		})
		assert.Panics(t, func() {
			err.WithCause(io.EOF)
		})
		assert.Panics(t, func() {
			err.WithCause(nil)
		})
	})
}

func TestNew(t *testing.T) {
	t.Run("captures the stack", func(t *testing.T) {
		err := New("test")

		assert.Equal(t, err.Error(), "test")
		assert.Equal(t, raisedIn(err), here())
		assert.Empty(t, fieldsOf(err))
		assert.Length(t, err.Unwrap(), 1)
	})
	t.Run("errors with the same text differ", func(t *testing.T) {
		assert.NotErrorIs(t, New("test"), New("test"))
	})
	t.Run("at package level keeps the init stack", func(t *testing.T) {
		assert.Equal(t, raisedIn(errInit), initFunction)
		assert.Equal(t, raisedIn(errInit.WithField("a", 1)), initFunction)
		assert.Equal(t, raisedIn(Wrap(errInit)), initFunction)
	})
}

func TestSentinel(t *testing.T) {
	t.Run("is a plain error", func(t *testing.T) {
		_, ok := errSentinel.(*Error)

		assert.Equal(t, errSentinel.Error(), "sentinel")
		assert.False(t, ok)
	})
	t.Run("derived errors capture the stack", func(t *testing.T) {
		assert.Equal(t, raisedIn(Wrap(errSentinel).WithField("a", 1)), here())
		assert.Equal(t, raisedIn(Newf("outer: %w", errSentinel)), here())
	})
	t.Run("derived errors are the sentinel", func(t *testing.T) {
		assert.ErrorIs(t, Wrap(errSentinel).WithField("id", 1), errSentinel)
		assert.ErrorIs(t, Newf("outer: %w", errSentinel), errSentinel)
		assert.ErrorIs(t, Wrap(fmt.Errorf("outer: %w", errSentinel)), errSentinel)
		assert.ErrorIs(t, New("outer").WithCause(errSentinel), errSentinel)
		assert.NotErrorIs(t, New("sentinel"), errSentinel)
	})
}

func TestNewf(t *testing.T) {
	t.Run("captures the stack", func(t *testing.T) {
		err := Newf("test %d", 5)

		assert.Equal(t, err.Error(), "test 5")
		assert.Equal(t, raisedIn(err), here())
	})
	t.Run("reuses the stack of a wrapped error", func(t *testing.T) {
		inner := func() *Error {
			return New("inner")
		}()
		err := Newf("outer: %w", inner)

		assert.Equal(t, err.Error(), "outer: inner")
		assert.Equal(t, err.StackTrace(), inner.StackTrace())
	})
}

func TestWrap(t *testing.T) {
	t.Run("nil, a nil error or a nil collection is nil", func(t *testing.T) {
		var missing *Error
		var none *MultiError

		assert.Nil(t, Wrap(nil))
		assert.Nil(t, Wrap(missing))
		assert.Nil(t, Wrap(none))
	})
	t.Run("an error is unchanged", func(t *testing.T) {
		err := New("test")

		assert.Same(t, Wrap(err), err)
	})
	t.Run("a plain error gets the current stack", func(t *testing.T) {
		err := Wrap(io.EOF)

		assert.Equal(t, err.Error(), "EOF")
		assert.Equal(t, err.Unwrap(), []error{io.EOF})
		assert.Equal(t, raisedIn(err), here())
	})
	t.Run("reuses the stack of a wrapped error", func(t *testing.T) {
		inner := func() *Error {
			return New("inner").WithField("a", 1)
		}()
		wrapped := fmt.Errorf("outer: %w", fmt.Errorf("middle: %w", inner))
		err := Wrap(wrapped)

		assert.Equal(t, err.Unwrap(), []error{wrapped})
		assert.Equal(t, err.StackTrace(), inner.StackTrace())
		assert.Empty(t, fieldsOf(err))
	})
	t.Run("a collection gets the current stack", func(t *testing.T) {
		member := func() *Error {
			return New("a")
		}()

		assert.Equal(t, raisedIn(Wrap(Join(io.EOF, member))), here())
		assert.Equal(t, raisedIn(Wrap(fmt.Errorf("%w, %w", io.EOF, member))), here())
	})
	t.Run("a nil error in the chain gets the current stack", func(t *testing.T) {
		var err *Error

		assert.Equal(t, raisedIn(Wrap(fmt.Errorf("outer: %w", err))), here())
		assert.Equal(t, raisedIn(Newf("outer: %w", err)), here())
	})
	t.Run("a struct literal keeps no stack", func(t *testing.T) {
		literal := &Error{}

		assert.Same(t, Wrap(literal), literal)
		assert.Empty(t, Wrap(fmt.Errorf("outer: %w", literal)).StackTrace())
	})
	t.Run("allocates the error and its stack", func(t *testing.T) {
		assert.Allocates(t, func() {
			errSink = Wrap(errSentinel)
		}, 2)
	})
}

func TestError_Error(t *testing.T) {
	err := Wrap(fmt.Errorf("outer: %w", io.EOF)).WithField("a", 1).WithCause(io.ErrClosedPipe)

	assert.Equal(t, err.Error(), "outer: EOF")
}

func TestError_Unwrap(t *testing.T) {
	t.Run("returns the underlying error", func(t *testing.T) {
		assert.Equal(t, Wrap(io.EOF).Unwrap(), []error{io.EOF})
	})
	t.Run("returns the underlying error, then the cause", func(t *testing.T) {
		assert.Equal(t, Wrap(io.EOF).WithCause(io.ErrClosedPipe).Unwrap(), []error{io.EOF, io.ErrClosedPipe})
	})
}

func TestError_Is(t *testing.T) {
	t.Run("copies match the error they came from", func(t *testing.T) {
		err := New("test")

		assert.ErrorIs(t, err.WithField("a", 1), err)
		assert.ErrorIs(t, err.WithCause(io.EOF), err)
		assert.ErrorIs(t, errInit.WithField("a", 1), errInit)
	})
	t.Run("matches through the underlying error", func(t *testing.T) {
		assert.ErrorIs(t, Newf("outer: %w", errSentinel), Wrap(errSentinel))
		assert.NotErrorIs(t, Wrap(errSentinel), Newf("outer: %w", errSentinel))
	})
	t.Run("matches through the cause, however deep", func(t *testing.T) {
		err := New("test").WithCause(errSentinel)

		assert.ErrorIs(t, err, Wrap(errSentinel))
		assert.ErrorIs(t, Wrap(fmt.Errorf("outer: %w", err)), Wrap(errSentinel))
		assert.NotErrorIs(t, fmt.Errorf("outer: %w", errSentinel), Wrap(errSentinel))
	})
	t.Run("nil target matches nothing", func(t *testing.T) {
		var target *Error

		assert.NotErrorIs(t, New("test"), target)
	})
	t.Run("target without an underlying error matches only itself", func(t *testing.T) {
		var target Error

		assert.ErrorIs(t, &target, &target)
		assert.NotErrorIs(t, target.WithField("a", 1), &target)
		assert.NotErrorIs(t, New("test"), &target)
	})
}

func TestError_Fields(t *testing.T) {
	t.Run("in the order they were last set", func(t *testing.T) {
		err := New("test").WithField("b", 2).WithField("a", 1).WithField("c", 3)

		assert.Equal(t, fieldsOf(err), []string{"b=2", "a=1", "c=3"})
	})
	t.Run("stops when the loop does", func(t *testing.T) {
		var keys []string
		for key := range New("test").WithField("a", 1).WithField("b", 2).Fields() {
			keys = append(keys, key)
			break
		}

		assert.Equal(t, keys, []string{"a"})
	})
	t.Run("of a wrapped error stay on it", func(t *testing.T) {
		inner := New("inner").WithField("a", 1)
		err := Newf("outer: %w", inner).WithField("b", 2)

		found, ok := AsType[*Error](fmt.Errorf("handler: %w", inner))

		assert.Equal(t, fieldsOf(err), []string{"b=2"})
		assert.True(t, ok)
		assert.Equal(t, fieldsOf(found), []string{"a=1"})
	})
	t.Run("allocates nothing", func(t *testing.T) {
		err := New("test").WithField("a", 1)

		assert.Allocates(t, func() {
			for _, value := range err.Fields() {
				valueSink = value
			}
		}, 0)
	})
}

func TestError_WithField(t *testing.T) {
	t.Run("derives a copy with the field", func(t *testing.T) {
		original := New("test").WithCause(io.EOF).WithField("a", 1)
		derived := original.WithField("b", 2)

		assert.Equal(t, fieldsOf(original), []string{"a=1"})
		assert.Equal(t, fieldsOf(derived), []string{"a=1", "b=2"})
		assert.Equal(t, derived.Unwrap(), original.Unwrap())
		assert.Equal(t, derived.StackTrace(), original.StackTrace())
	})
	t.Run("replaces a field with the same key", func(t *testing.T) {
		original := New("test").WithField("a", 1).WithField("b", 2)
		derived := original.WithField("a", 3)

		assert.Equal(t, fieldsOf(original), []string{"a=1", "b=2"})
		assert.Equal(t, fieldsOf(derived), []string{"b=2", "a=3"})
	})
	t.Run("allocates the copy and its fields", func(t *testing.T) {
		err := Wrap(errSentinel).WithField("a", 1)

		assert.Allocates(t, func() {
			errSink = err.WithField("b", 2)
		}, 2)
	})
}

func TestError_WithCause(t *testing.T) {
	t.Run("attaches the cause", func(t *testing.T) {
		original := New("test").WithField("a", 1)
		err := original.WithCause(io.EOF)

		assert.Equal(t, err.Unwrap(), []error{original.Unwrap()[0], io.EOF})
		assert.Equal(t, fieldsOf(err), fieldsOf(original))
		assert.Equal(t, err.StackTrace(), original.StackTrace())
		assert.Length(t, original.Unwrap(), 1)
	})
	t.Run("nil, a nil error or a nil or empty collection attaches nothing", func(t *testing.T) {
		err := New("test")
		var missing *Error
		var none *MultiError

		assert.Equal(t, err.WithCause(nil).Unwrap(), err.Unwrap())
		assert.Equal(t, err.WithCause(missing).Unwrap(), err.Unwrap())
		assert.Equal(t, err.WithCause(none).Unwrap(), err.Unwrap())
		assert.Equal(t, err.WithCause(NewMulti()).Unwrap(), err.Unwrap())
		assert.Same(t, err.WithCause(io.EOF).WithCause(NewMulti()).Unwrap()[1], io.EOF)
	})
	t.Run("a second cause is joined", func(t *testing.T) {
		err := New("test").WithCause(io.EOF).WithCause(io.ErrClosedPipe)

		joined, ok := err.Unwrap()[1].(*MultiError)

		assert.True(t, ok)
		assert.Equal(t, joined.Unwrap(), []error{io.EOF, io.ErrClosedPipe})
	})
	t.Run("causes stay flat", func(t *testing.T) {
		err := New("test").WithCause(io.EOF).WithCause(io.ErrClosedPipe).WithCause(Join(io.ErrShortWrite, io.ErrNoProgress))

		assert.Equal(t, err.Unwrap()[1].(*MultiError).Unwrap(), []error{io.EOF, io.ErrClosedPipe, io.ErrShortWrite, io.ErrNoProgress})
	})
	t.Run("a collection adds a copy of its members", func(t *testing.T) {
		errs := Join(io.EOF, io.ErrClosedPipe).(*MultiError)
		err := New("test").WithCause(errs)
		errs.Add(io.ErrShortWrite)

		assert.Equal(t, err.Unwrap()[1].(*MultiError).Unwrap(), []error{io.EOF, io.ErrClosedPipe})
		assert.Same(t, New("test").WithCause(Join(io.EOF)).Unwrap()[1], io.EOF)
	})
	t.Run("a nested collection adds a copy of its members", func(t *testing.T) {
		nested := Join(io.EOF, io.ErrClosedPipe).(*MultiError)
		err := New("test").WithCause(Join(io.ErrUnexpectedEOF, nested))
		single := New("test").WithCause(Join(nested))
		nested.Add(io.ErrShortWrite)

		assert.Equal(t, err.Unwrap()[1].(*MultiError).Unwrap(), []error{io.ErrUnexpectedEOF, io.EOF, io.ErrClosedPipe})
		assert.Equal(t, single.Unwrap()[1].(*MultiError).Unwrap(), []error{io.EOF, io.ErrClosedPipe})
		assert.Length(t, New("test").WithCause(Join(NewMulti())).Unwrap(), 1)
	})
	t.Run("a collection as the first cause is flattened by the next", func(t *testing.T) {
		err := New("test").WithCause(Join(io.EOF, io.ErrClosedPipe)).WithCause(io.ErrShortWrite)

		assert.Equal(t, err.Unwrap()[1].(*MultiError).Unwrap(), []error{io.EOF, io.ErrClosedPipe, io.ErrShortWrite})
	})
	t.Run("derived errors do not share causes", func(t *testing.T) {
		base := New("test").WithCause(io.EOF)
		a := base.WithCause(io.ErrClosedPipe)
		b := base.WithCause(io.ErrUnexpectedEOF)

		assert.Equal(t, a.Unwrap()[1].(*MultiError).Unwrap(), []error{io.EOF, io.ErrClosedPipe})
		assert.Equal(t, b.Unwrap()[1].(*MultiError).Unwrap(), []error{io.EOF, io.ErrUnexpectedEOF})
	})
	t.Run("causes found by Is and As", func(t *testing.T) {
		cause := &fsError{}
		err := New("test").WithCause(cause).WithCause(io.EOF)

		found, ok := AsType[*fsError](err)

		assert.True(t, ok)
		assert.Same(t, found, cause)
		assert.ErrorIs(t, err, io.EOF)
	})
}

func TestError_StackTrace(t *testing.T) {
	err := New("test")
	err.StackTrace()[0] = 0

	assert.Equal(t, raisedIn(err), here())
}

func TestError_Frames(t *testing.T) {
	t.Run("innermost call first", func(t *testing.T) {
		var functions []string
		for frame := range New("test").Frames() {
			functions = append(functions, frame.Function)
			break
		}

		assert.Equal(t, functions, []string{here()})
	})
	t.Run("none without a stack", func(t *testing.T) {
		var err Error

		assert.Empty(t, slices.Collect(err.Frames()))
	})
}

func TestError_Format(t *testing.T) {
	t.Run("message only, honoring width, precision and flags", func(t *testing.T) {
		err := New("test").WithField("a", 1)

		assert.Equal(t, fmt.Sprintf("%s", err), "test")
		assert.Equal(t, fmt.Sprintf("%v", err), "test")
		assert.Equal(t, fmt.Sprintf("%q", err), `"test"`)
		assert.Equal(t, fmt.Sprintf("[%6s]", err), "[  test]")
		assert.Equal(t, fmt.Sprintf("[%-6.2s]", err), "[te    ]")
	})
	t.Run("prints the fields in the order they were last set, the stack and the cause", func(t *testing.T) {
		err := New("test").WithField("b", 2).WithField("a", 1).WithCause(io.EOF)

		assert.Equal(t, fmt.Sprintf("%+v", err), "test\n\tb=2\n\ta=1"+stackAt(err, 1)+"\n\tcaused by: EOF")
	})
	t.Run("indents the details of a nested cause one tab further", func(t *testing.T) {
		cause := func() *Error {
			return New("a").WithCause(io.EOF)
		}()
		err := New("root").WithCause(cause)

		assert.Equal(t, fmt.Sprintf("%+v", err), "root"+stackAt(err, 1)+"\n\tcaused by: a"+stackAt(cause, 2)+"\n\t\tcaused by: EOF")
	})
	t.Run("prints every member of a joined cause as its own cause", func(t *testing.T) {
		joined := New("root").WithCause(io.EOF).WithCause(io.ErrClosedPipe)
		collection := New("root").WithCause(Join(io.EOF, io.ErrClosedPipe))

		assert.Equal(t, fmt.Sprintf("%+v", joined), "root"+stackAt(joined, 1)+"\n\tcaused by: EOF\n\tcaused by: io: read/write on closed pipe")
		assert.Equal(t, fmt.Sprintf("%+v", collection), "root"+stackAt(collection, 1)+"\n\tcaused by: EOF\n\tcaused by: io: read/write on closed pipe")
	})
	t.Run("leaves out the fields and cause of an error wrapped with %w", func(t *testing.T) {
		inner := func() *Error {
			return New("inner").WithField("a", 1).WithCause(io.EOF)
		}()

		assert.Equal(t, fmt.Sprintf("%+v", Newf("outer: %w", inner)), "outer: inner"+stackAt(inner, 1))
	})
	t.Run("prints the underlying error with %+v", func(t *testing.T) {
		err := Wrap(&detailedError{})

		assert.Equal(t, fmt.Sprintf("%+v", err), "detailed with details"+stackAt(err, 1))
	})
	t.Run("prints the fields and stack after the last member of an underlying collection", func(t *testing.T) {
		member := func() *Error {
			return New("a").WithField("x", 1)
		}()
		err := Wrap(Join(member, io.EOF)).WithField("k", 2)

		assert.Equal(t, fmt.Sprintf("%+v", err), "a\n\tx=1"+stackAt(member, 1)+"\nEOF\n\tk=2"+stackAt(err, 1))
	})
	t.Run("multiline details are indented", func(t *testing.T) {
		err := New("line one\nline two").WithField("a", "value one\nvalue two")

		assert.Equal(t, fmt.Sprintf("%+v", err), "line one\nline two\n\ta=value one\n\tvalue two"+stackAt(err, 1))
	})
}

func TestError_GoString(t *testing.T) {
	t.Run("keyed literal of the fields that are set", func(t *testing.T) {
		assert.Equal(t, fmt.Sprintf("%#v", New("test")), `&errors.Error{err:&errors.errorString{s:"test"}}`)
		assert.Equal(t, fmt.Sprintf("%#v", New("test").WithField("a", 1)), `&errors.Error{err:&errors.errorString{s:"test"}, fields:errors.fieldList{errors.field{key:"a", value:1}}}`)
		assert.Equal(t, fmt.Sprintf("%#v", Wrap(errSentinel).WithCause(io.EOF)), `&errors.Error{err:&errors.errorString{s:"sentinel"}, cause:&errors.errorString{s:"EOF"}}`)
	})
	t.Run("foreign wrapper as fmt prints it", func(t *testing.T) {
		assert.HasPrefix(t, fmt.Sprintf("%#v", Newf("outer: %w", io.EOF)), `&errors.Error{err:&fmt.wrapError{msg:"outer: EOF", err:(*errors.errorString)(0x`)
	})
}

func TestError_LogValue(t *testing.T) {
	t.Run("logs the message and the fields in the order they were last set", func(t *testing.T) {
		assert.Equal(t, logged(New("test").WithField("b", 2).WithField("a", 1)), "err.msg=test err.fields.b=2 err.fields.a=1")
	})
	t.Run("fields do not collide with the message and cause", func(t *testing.T) {
		assert.Equal(t, logged(New("test").WithField("msg", "a").WithField("cause", "b").WithCause(io.EOF)), "err.msg=test err.fields.msg=a err.fields.cause=b err.cause=EOF")
	})
	t.Run("logs a plain cause by its message", func(t *testing.T) {
		assert.Equal(t, logged(New("test").WithCause(io.EOF)), "err.msg=test err.cause=EOF")
	})
	t.Run("logs an error cause as a nested group", func(t *testing.T) {
		assert.Equal(t, logged(New("test").WithCause(New("inner").WithField("a", 1))), "err.msg=test err.cause.msg=inner err.cause.fields.a=1")
	})
	t.Run("logs joined causes keyed by index", func(t *testing.T) {
		err := New("test").WithCause(io.EOF).WithCause(New("inner").WithField("a", 1))

		assert.Equal(t, logged(err), "err.msg=test err.cause.0=EOF err.cause.1.msg=inner err.cause.1.fields.a=1")
	})
}

func ExampleNew() {
	err := New("boom")

	fmt.Printf("%v\n", err)
	fmt.Printf("%q\n", err)
	// Output:
	// boom
	// "boom"
}

func ExampleNewf() {
	err := Newf("load user %d: %w", 42, ErrNotFound)

	fmt.Println(err)
	// Output:
	// load user 42: not found
}

func ExampleWrap() {
	inner := New("connection refused")
	err := Wrap(fmt.Errorf("load config: %w", inner))

	fmt.Println(err)
	fmt.Println(slices.Equal(err.StackTrace(), inner.StackTrace()))
	// Output:
	// load config: connection refused
	// true
}

func ExampleError_Fields() {
	err := Wrap(ErrNotFound).WithField("id", 42).WithField("table", "users")

	fmt.Println(err)
	for key, value := range err.Fields() {
		fmt.Println(key, value)
	}
	// Output:
	// not found
	// id 42
	// table users
}

func ExampleError_WithCause() {
	cause := New("connection refused").WithField("port", 5432)
	err := New("could not load config").WithCause(cause).WithCause(io.ErrClosedPipe)

	fmt.Println(err)
	fmt.Println(Is(err, io.ErrClosedPipe))
	// Output:
	// could not load config
	// true
}

func ExampleError_Format() {
	err := New("could not load config").WithField("path", "config.yml").WithCause(io.EOF)

	fmt.Printf("%+v\n", err)
	// The stack trace holds file paths that depend on where the module is built, so this
	// example has no checked output. It prints something like:
	//
	// could not load config
	// 	path=config.yml
	// 	github.com/gravitton/errors_test.ExampleError_Format
	// 		/app/error_test.go:532
	// 	...
	// 	caused by: EOF
}

func ExampleError_GoString() {
	var zero Error
	err := New("boom")

	fmt.Printf("%#v\n", &zero)
	fmt.Printf("%#v\n", err)
	fmt.Printf("%#v\n", err.WithField("id", 42))
	fmt.Printf("%#v\n", err.WithCause(io.EOF))
	// Output:
	// &errors.Error{}
	// &errors.Error{err:&errors.errorString{s:"boom"}}
	// &errors.Error{err:&errors.errorString{s:"boom"}, fields:errors.fieldList{errors.field{key:"id", value:42}}}
	// &errors.Error{err:&errors.errorString{s:"boom"}, cause:&errors.errorString{s:"EOF"}}
}

func ExampleError_LogValue() {
	cause := New("connection refused").WithField("port", 5432)
	err := Wrap(ErrNotFound).WithField("id", 42).WithCause(cause)

	newLogger().Error("load user", "err", err)
	// Output:
	// level=ERROR msg="load user" err.msg="not found" err.fields.id=42 err.cause.msg="connection refused" err.cause.fields.port=5432
}

func here() string {
	pc, _, _, _ := runtime.Caller(1)

	return runtime.FuncForPC(pc).Name()
}

func raisedIn(err *Error) string {
	frame, _ := runtime.CallersFrames(err.StackTrace()).Next()

	return frame.Function
}

func fieldsOf(err *Error) []string {
	var fields []string
	for key, value := range err.Fields() {
		fields = append(fields, fmt.Sprintf("%s=%v", key, value))
	}

	return fields
}

func logged(err error) string {
	b := &strings.Builder{}
	handler := slog.NewTextHandler(b, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key != "err" {
				return slog.Attr{}
			}

			return attr
		},
	})

	slog.New(handler).Error("", "err", err)

	return strings.TrimSpace(b.String())
}

func newLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Attr{}
			}

			return attr
		},
	}))
}

func stackAt(err *Error, level int) string {
	b := &strings.Builder{}
	indent := strings.Repeat("\t", level)

	frames := runtime.CallersFrames(err.StackTrace())
	for {
		frame, more := frames.Next()
		fmt.Fprintf(b, "\n%s%s\n%s\t%s:%d", indent, frame.Function, indent, frame.File, frame.Line)

		if !more {
			return b.String()
		}
	}
}

type detailedError struct{}

func (e *detailedError) Error() string {
	return "detailed"
}

func (e *detailedError) Format(s fmt.State, verb rune) {
	fmt.Fprint(s, "detailed with details")
}

type fsError struct{}

func (e *fsError) Error() string {
	return "fs"
}

var (
	errSink   error
	valueSink any

	errSentinel = Sentinel("sentinel")
	ErrNotFound = Sentinel("not found")
	errInit     = New("init")

	initFunction = here()
)
