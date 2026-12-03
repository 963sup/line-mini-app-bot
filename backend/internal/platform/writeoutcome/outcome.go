// Package writeoutcome distinguishes a failed result read from a rejected write.
package writeoutcome

type committedError struct{ cause error }

func (e committedError) Error() string { return e.cause.Error() }
func (e committedError) Unwrap() error { return e.cause }
func (committedError) WriteCommitted() {}

func AfterCommit[T any](value T, err error) (T, error) {
	if err != nil {
		err = committedError{cause: err}
	}
	return value, err
}
