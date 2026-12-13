// Package errs builds structured errors for Go 1.27 on top of [log/slog]. An
// [Error] carries a message, an optional cause, slog attributes, its creation
// time and a stack trace.
//
// # Attributes
//
// Attributes are plain [log/slog.Attr] values, so anything slog can log can
// be attached with [New] or [Wrap]. A typed [Key] creates an attribute and
// reads it back from any error chain without type assertions, and [Code] and
// [Public] are predefined keys for a machine-readable error code and a
// message that is safe to show to end users:
//
//	const UserID errs.Key[int] = "user_id"
//
//	err := errs.New("user not found", errs.Code.Attr("USER_NOT_FOUND"), UserID.Attr(id))
//	err = errs.Wrap(err, "get profile", slog.String("route", "/users/{id}"))
//
//	code, _ := errs.Code.From(err) // "USER_NOT_FOUND"
//	id, _ := UserID.From(err)      // an int, no type assertion
//
// When errors from this package wrap each other, [Error.Attrs] merges the
// attributes of the whole chain and [Key.From] returns the innermost value,
// because it is closest to where the error happened. [Key.Outer] returns the
// outermost value instead, so an outer layer can override a status code or a
// public message that a lower layer set. A chain that branches, as made by
// [errors.Join], is walked in depth-first pre-order, the order in which
// [errors.Is] visits it, so the attributes of every branch are seen; a later
// branch counts as further in than an earlier one.
//
// # Sentinels
//
// Declare package-level sentinel errors with [Sentinel], which records no
// time or stack trace, and wrap them where they are returned. [Error.Time],
// [Error.Stack], %+v and logging use the innermost error that has a stack
// trace, so they report where the failure happened rather than the
// program's initialization.
//
// # Inspection and logging
//
// Errors support [errors.Is] and [errors.As] through Unwrap; [From] returns
// the outermost [Error] of a chain. %+v prints the attributes and the stack
// trace, [Error.Stack] iterates over the stack frames, and Error implements
// [log/slog.LogValuer], so logging an error expands it into a group.
// [Recover] turns a panic into an error that keeps the panicking stack.
//
// The package is inspired by samber/oops and pkg/errors.
package errs
