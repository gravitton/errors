package errors_test

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/gravitton/assert"
	. "github.com/gravitton/errors"
)

func TestMultiError(t *testing.T) {
	t.Run("zero value is usable", func(t *testing.T) {
		var errs MultiError
		errs.Add(io.EOF)

		assert.Equal(t, errs.Len(), 1)
		assert.Equal(t, errs.Error(), "EOF")
	})
	t.Run("nil receiver is readable", func(t *testing.T) {
		var errs *MultiError

		assert.Equal(t, errs.Error(), "<nil>")
		assert.Equal(t, fmt.Sprintf("%v|%+v|%#v", errs, errs, errs), "<nil>|<nil>|(*errors.MultiError)(nil)")
		assert.Empty(t, errs.Unwrap())
		assert.Equal(t, errs.Len(), 0)
		assert.NoError(t, errs.ErrorOrNil())
		assert.Equal(t, logged(errs), "err=<nil>")
		assert.NotErrorIs(t, errs, io.EOF)
	})
	t.Run("nil receiver panics when built on", func(t *testing.T) {
		var errs *MultiError

		assert.Panics(t, func() {
			errs.Add(io.EOF)
		})
	})
	t.Run("concurrent adds are all kept", func(t *testing.T) {
		errs := NewMulti()

		wg := sync.WaitGroup{}

		for i := range 10 {
			wg.Go(func() {
				for j := range 100 {
					errs.Add(Newf("err-%d-%d", i, j))
				}
			})
		}

		wg.Wait()

		assert.Equal(t, errs.Len(), 1000)
	})
	t.Run("concurrent reads while adding", func(t *testing.T) {
		errs := NewMulti()

		wg := sync.WaitGroup{}

		for i := range 10 {
			wg.Go(func() {
				for j := range 100 {
					errs.Add(Newf("err-%d-%d", i, j))
				}
			})

			wg.Go(func() {
				for range 100 {
					_ = errs.Error()
					_ = errs.GoString()
					_ = errs.LogValue()
					_ = errs.ErrorOrNil()
					_ = append(errs.Unwrap(), io.EOF)
				}
			})
		}

		wg.Wait()

		assert.Equal(t, errs.Len(), 1000)
	})
}

func TestNewMulti(t *testing.T) {
	errs := NewMulti()

	assert.Equal(t, errs.Error(), "")
	assert.Equal(t, errs.Len(), 0)
	assert.Length(t, errs.Unwrap(), 0)
	assert.NoError(t, errs.ErrorOrNil())
}

func TestJoin(t *testing.T) {
	t.Run("no errors is nil", func(t *testing.T) {
		assert.NoError(t, Join())
	})
	t.Run("all nil is nil", func(t *testing.T) {
		var missing *Error
		var none *MultiError

		assert.NoError(t, Join(nil, nil))
		assert.NoError(t, Join(missing, none))
	})
	t.Run("single error keeps its message", func(t *testing.T) {
		err1 := errors.New("foo")
		err := Join(err1)

		assert.Error(t, err)
		assert.Equal(t, err.Error(), "foo")
		assert.ErrorIs(t, err, err1)
	})
	t.Run("messages joined by newlines", func(t *testing.T) {
		err1 := errors.New("foo")
		err2 := errors.New("bar")
		err := Join(err1, err2)

		assert.Error(t, err)
		assert.Equal(t, err.Error(), "foo\nbar")
		assert.ErrorIs(t, err, err1)
		assert.ErrorIs(t, err, err2)
	})
	t.Run("skips nils", func(t *testing.T) {
		err1 := errors.New("foo")
		err := Join(nil, err1, nil)

		assert.Error(t, err)
		assert.Equal(t, err.Error(), "foo")
	})
	t.Run("collection found by As", func(t *testing.T) {
		err := Join(errors.New("foo"), errors.New("bar"))

		errs, ok := AsType[*MultiError](err)

		assert.True(t, ok)
		assert.Equal(t, errs.Len(), 2)
	})
	t.Run("member found by As", func(t *testing.T) {
		member := &fsError{}
		err := Join(errors.New("foo"), member)

		found, ok := AsType[*fsError](err)

		assert.True(t, ok)
		assert.Same(t, found, member)
	})
}

func TestMultiError_Add(t *testing.T) {
	t.Run("adds an error", func(t *testing.T) {
		errs := NewMulti()

		err1 := errors.New("foo")
		errs.Add(err1)

		assert.Equal(t, errs.Unwrap(), []error{err1})
		assert.Error(t, errs.ErrorOrNil())
	})
	t.Run("adds several errors in order", func(t *testing.T) {
		errs := NewMulti()

		err1 := errors.New("foo")
		err2 := errors.New("bar")

		errs.Add(err1, err2)

		assert.Equal(t, errs.Len(), 2)
		assert.Equal(t, errs.Unwrap(), []error{err1, err2})
		assert.Error(t, errs.ErrorOrNil())
	})
	t.Run("skips nils", func(t *testing.T) {
		errs := NewMulti()

		errs.Add()
		errs.Add(nil)
		errs.Add(nil, nil)

		assert.Length(t, errs.Unwrap(), 0)
		assert.NoError(t, errs.ErrorOrNil())
	})
	t.Run("skips a nil error and a nil collection", func(t *testing.T) {
		errs := NewMulti()
		var missing *Error
		var none *MultiError

		errs.Add(missing, none, Wrap(nil))

		assert.Length(t, errs.Unwrap(), 0)
		assert.NoError(t, errs.ErrorOrNil())
	})
	t.Run("keeps an empty collection that may be added to later", func(t *testing.T) {
		errs := NewMulti()
		member := NewMulti()

		errs.Add(member)
		member.Add(io.EOF)

		assert.Equal(t, errs.Len(), 1)
		assert.ErrorIs(t, errs, io.EOF)
	})
}

func TestMultiError_Error(t *testing.T) {
	t.Run("messages joined by newlines", func(t *testing.T) {
		assert.Equal(t, Join(errors.New("foo"), errors.New("bar")).Error(), "foo\nbar")
	})
	t.Run("nested collections are flat text", func(t *testing.T) {
		errs := Join(io.EOF, Join(io.ErrUnexpectedEOF, io.ErrClosedPipe))

		assert.Equal(t, errs.Error(), "EOF\nunexpected EOF\nio: read/write on closed pipe")
	})
}

func TestMultiError_Unwrap(t *testing.T) {
	t.Run("members visible to Is", func(t *testing.T) {
		errs := NewMulti()

		err1 := errors.New("foo")
		err2 := errors.New("bar")

		assert.NotErrorIs(t, errs, err1)
		assert.NotErrorIs(t, errs, err2)

		errs.Add(err1)

		assert.ErrorIs(t, errs, err1)
		assert.NotErrorIs(t, errs, err2)

		errs.Add(err2)

		assert.ErrorIs(t, errs, err1)
		assert.ErrorIs(t, errs, err2)
	})
	t.Run("returns a copy", func(t *testing.T) {
		errs := NewMulti()
		errs.Add(io.EOF, io.ErrUnexpectedEOF)

		unwrapped := errs.Unwrap()
		unwrapped[0] = io.ErrNoProgress
		errs.Add(io.ErrClosedPipe)

		assert.Equal(t, unwrapped, []error{io.ErrNoProgress, io.ErrUnexpectedEOF})
		assert.Equal(t, errs.Unwrap(), []error{io.EOF, io.ErrUnexpectedEOF, io.ErrClosedPipe})
	})
}

func TestMultiError_Len(t *testing.T) {
	errs := NewMulti()
	errs.Add(io.EOF, nil, io.ErrClosedPipe)

	assert.Equal(t, errs.Len(), 2)
}

func TestMultiError_ErrorOrNil(t *testing.T) {
	errs := NewMulti()
	errs.Add(io.EOF)

	err := errs.ErrorOrNil()
	errs.Add(io.ErrClosedPipe)

	assert.Same(t, err, error(errs))
	assert.ErrorIs(t, err, io.ErrClosedPipe)
}

func TestMultiError_Format(t *testing.T) {
	t.Run("message only, honoring width, precision and flags", func(t *testing.T) {
		errs := Join(New("foo").WithField("k", 1), io.EOF)

		assert.Equal(t, fmt.Sprintf("%s", errs), "foo\nEOF")
		assert.Equal(t, fmt.Sprintf("%q", Join(io.EOF)), `"EOF"`)
		assert.Equal(t, fmt.Sprintf("[%5s]", Join(io.EOF)), "[  EOF]")
		assert.Equal(t, fmt.Sprintf("[%-5.2s]", Join(io.EOF)), "[EO   ]")
	})
	t.Run("joins the members printed with %+v by newlines", func(t *testing.T) {
		err1 := func() *Error {
			return New("foo").WithField("k", 1).WithCause(io.EOF)
		}()
		errs := Join(err1, errors.New("a\nb"))

		assert.Equal(t, fmt.Sprintf("%+v", errs), "foo\n\tk=1"+stackAt(err1, 1)+"\n\tcaused by: EOF\na\nb")
	})
	t.Run("empty collection prints nothing", func(t *testing.T) {
		assert.Equal(t, fmt.Sprintf("%+v", NewMulti()), "")
		assert.Equal(t, fmt.Sprintf("%v", NewMulti()), "")
	})
}

func TestMultiError_GoString(t *testing.T) {
	t.Run("empty collection has no members", func(t *testing.T) {
		assert.Equal(t, fmt.Sprintf("%#v", NewMulti()), "&errors.MultiError{}")
	})
	t.Run("members formatted with %#v", func(t *testing.T) {
		assert.Equal(t, fmt.Sprintf("%#v", Join(errors.New("foo"), io.EOF)), `&errors.MultiError{errs:[]error{&errors.errorString{s:"foo"}, &errors.errorString{s:"EOF"}}}`)
	})
}

func TestMultiError_LogValue(t *testing.T) {
	t.Run("logs members keyed by index", func(t *testing.T) {
		errs := Join(New("a").WithField("x", 1), io.EOF)

		assert.Equal(t, logged(errs), "err.0.msg=a err.0.fields.x=1 err.1=EOF")
	})
	t.Run("empty collection is left out", func(t *testing.T) {
		assert.Equal(t, logged(NewMulti()), "")
	})
}

func ExampleMultiError() {
	errs := NewMulti()
	fmt.Println(errs.ErrorOrNil())

	errs.Add(nil, io.EOF)
	errs.Add(Join(io.ErrUnexpectedEOF, io.ErrClosedPipe))

	fmt.Printf("%v\n", errs)
	// Output:
	// <nil>
	// EOF
	// unexpected EOF
	// io: read/write on closed pipe
}

func ExampleJoin() {
	fmt.Println(Join(nil, nil))
	fmt.Println(Join(io.EOF, nil))
	fmt.Println(Join(io.EOF, New("line one\nline two"), io.ErrClosedPipe))
	// Output:
	// <nil>
	// EOF
	// EOF
	// line one
	// line two
	// io: read/write on closed pipe
}

func ExampleMultiError_Format() {
	errs := Join(New("connection refused").WithField("port", 5432), io.EOF)

	fmt.Printf("%+v\n", errs)
	// The stack trace holds file paths that depend on where the module is built, so this
	// example has no checked output. It prints something like:
	//
	// connection refused
	// 	port=5432
	// 	github.com/gravitton/errors_test.ExampleMultiError_Format
	// 		/app/multi_test.go:338
	// 	...
	// EOF
}

func ExampleMultiError_GoString() {
	fmt.Printf("%#v\n", NewMulti())
	fmt.Printf("%#v\n", Join(io.EOF, New("boom").WithField("id", 42)))
	// Output:
	// &errors.MultiError{}
	// &errors.MultiError{errs:[]error{&errors.errorString{s:"EOF"}, &errors.Error{err:&errors.errorString{s:"boom"}, fields:errors.fieldList{errors.field{key:"id", value:42}}}}}
}

func ExampleMultiError_LogValue() {
	errs := Join(New("connection refused").WithField("port", 5432), io.EOF)

	newLogger().Error("load users", "err", errs)
	// Output:
	// level=ERROR msg="load users" err.0.msg="connection refused" err.0.fields.port=5432 err.1=EOF
}
