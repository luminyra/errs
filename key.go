package errs

import "log/slog"

// Key names an error attribute whose value has type T. It creates the
// attribute with Attr and reads it back from any error chain with From or
// Outer, without type assertions:
//
//	const UserID errs.Key[int] = "user_id"
//
//	err := errs.New("user not found", UserID.Attr(42))
//	id, ok := UserID.From(err) // 42, true
type Key[T any] string

const (
	// Code is the machine-readable error code, such as "USER_NOT_FOUND".
	Code Key[string] = "code"

	// Public is a message that is safe to show to end users, unlike the
	// error message itself.
	Public Key[string] = "public"
)

// typed keeps the original Go value of an attribute created by [Key.Attr], so
// that [Key.From] returns it unchanged. slog itself would turn an int into an
// int64, for example. Handlers resolve it to the plain value when logging.
type typed[T any] struct{ v T }

func (t typed[T]) LogValue() slog.Value { return slog.AnyValue(t.v) }

// Attr returns the attribute k = v.
func (k Key[T]) Attr(v T) slog.Attr {
	return slog.Any(string(k), typed[T]{v})
}

// From returns the value of the innermost attribute named k in the chain of
// err: the one closest to where the error happened, which suits logs and
// diagnostics, such as the ID of the row that was missing. Use [Key.Outer]
// for a value that an outer layer may override.
//
// When the chain branches, as with [errors.Join] or [fmt.Errorf] with
// several %w verbs, every branch is searched. The errors of this package in
// the chain are ordered by a depth-first pre-order walk, the order in which
// [errors.Is] visits them: an error comes before its cause, and the
// branches of a join follow one another in order. The innermost attribute
// is the last one in that order, so in errors.Join(a, b) a value in b wins
// over one in a; the outermost is the first.
//
// For an attribute that was
// not created by [Key.Attr], such as one made with [slog.Int], the value
// must have the type that [slog.Value.Any] returns, which is int64 for
// [slog.Int].
func (k Key[T]) From(err error) (T, bool) {
	return k.find(err, false)
}

// Outer returns the value of the outermost attribute named k in the chain
// of err, so an outer layer, such as an API boundary, overrides the value a
// lower layer gave. It suits values where whoever handled the error last
// decides, such as a status code or a message for end users. Otherwise it
// behaves like [Key.From]; in a branching chain the outermost attribute is
// the first one in the order described there, so in errors.Join(a, b) a
// value in a wins over one in b.
func (k Key[T]) Outer(err error) (T, bool) {
	return k.find(err, true)
}

func (k Key[T]) find(err error, outer bool) (T, bool) {
	var zero T
	var buf [maxInlineChain]*Error
	a, ok := lookup(appendTree(buf[:0], err), string(k), outer)
	if !ok {
		return zero, false
	}
	if t, ok := a.Value.Any().(typed[T]); ok {
		return t.v, true
	}
	v, ok := a.Value.Resolve().Any().(T)
	return v, ok
}
