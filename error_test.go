package errs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestWrapNil(t *testing.T) {
	if Wrap(nil, "x") != nil || Wrap(nil, "", Code.Attr("c")) != nil {
		t.Fatal("wrapping nil must return nil")
	}
}

func TestMessagesAndChain(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{name: "new", err: New("boom"), expected: "boom"},
		{name: "errorf keeps %w", err: Errorf("open: %w", fs.ErrNotExist), expected: "open: file does not exist"},
		{name: "wrap with message", err: Wrap(Errorf("open: %w", fs.ErrNotExist), "load cfg"), expected: "load cfg: open: file does not exist"},
		{name: "wrap without message", err: Wrap(fs.ErrNotExist, ""), expected: "file does not exist"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.expected {
				t.Errorf("got %q, expected %q", got, tt.expected)
			}
		})
	}
	if err := Wrap(Errorf("open: %w", fs.ErrNotExist), "load"); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the chain must reach the wrapped sentinel")
	}
	if e, _ := From(New("x")); e.Unwrap() != nil {
		t.Error("New must not have a cause")
	}
}

func TestAttrsMergeAcrossChain(t *testing.T) {
	inner := New("x", slog.String("a", "inner"), slog.String("b", "inner"), userID.Attr(1))
	outer := Wrap(inner, "y", slog.String("c", "outer"), slog.String("a", "outer"))

	e, ok := From(outer)
	if !ok {
		t.Fatal("From failed")
	}
	var got []string
	for _, a := range e.Attrs() {
		got = append(got, a.String())
	}
	expected := "c=outer a=inner b=inner user_id=1"
	if strings.Join(got, " ") != expected {
		t.Errorf("Attrs = %v, expected %s", got, expected)
	}

	innerErr, _ := From(inner)
	if !e.Time().Equal(innerErr.Time()) {
		t.Error("Time must come from the innermost error")
	}
}

// errSentinel is created while the package initializes, like a real sentinel.
var errSentinel = Sentinel("lib: invalid token", Code.Attr("LIB_INVALID"))

func TestSentinel(t *testing.T) {
	bare, _ := From(errSentinel)
	if !bare.Time().IsZero() {
		t.Errorf("a sentinel has time %v, want zero", bare.Time())
	}
	for f := range bare.Stack() {
		t.Errorf("a sentinel has stack frame %s", f.Function)
	}
	if got := fmt.Sprintf("%+v", errSentinel); got != "lib: invalid token\ncode: LIB_INVALID" {
		t.Errorf("%%+v = %q", got)
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Error("failed", "err", errSentinel)
	if out := buf.String(); !strings.Contains(out, "err.code=LIB_INVALID") ||
		strings.Contains(out, "err.time=") || strings.Contains(out, "err.stacktrace=") {
		t.Errorf("log of a bare sentinel = %s", out)
	}

	before := time.Now()
	err := Wrap(Errorf("verify: %w", errSentinel), "handle request")
	if !errors.Is(err, errSentinel) || errors.Is(err, Sentinel("lib: invalid token")) {
		t.Fatal("errors.Is must compare sentinels by identity")
	}
	if code, _ := Code.From(err); code != "LIB_INVALID" {
		t.Errorf("sentinel attribute = %q", code)
	}
	e, _ := From(err)
	if e.Time().Before(before) {
		t.Errorf("Time = %v, want the time of Errorf, after %v", e.Time(), before)
	}
	// The innermost error with a stack trace is the one Errorf made.
	errorf, _ := errors.AsType[*Error](e.Unwrap())
	if !e.Time().Equal(errorf.Time()) {
		t.Error("Time must come from the innermost error with a stack trace")
	}
	for f := range e.Stack() {
		if !strings.HasSuffix(f.Function, "TestSentinel") {
			t.Errorf("first frame = %q, want the wrapping function", f.Function)
		}
		break
	}
	if verbose := fmt.Sprintf("%+v", err); !strings.Contains(verbose, "--- stack ---\n") || !strings.Contains(verbose, "TestSentinel") {
		t.Errorf("%%+v of a wrapped sentinel = %s", verbose)
	}
}

func TestSentinelCopiesAttrs(t *testing.T) {
	attrs := []slog.Attr{slog.String("k", "v")}
	err := Sentinel("x", attrs...)
	attrs[0] = slog.String("k", "changed")
	if v, _ := Key[string]("k").From(err); v != "v" {
		t.Errorf("Sentinel must copy its attributes, got %q", v)
	}
}

func TestAttrsAreCopied(t *testing.T) {
	attrs := []slog.Attr{slog.String("k", "v")}
	err := New("x", attrs...)
	attrs[0] = slog.String("k", "changed")
	if v, _ := Key[string]("k").From(err); v != "v" {
		t.Errorf("New must copy its attributes, got %q", v)
	}
}

func TestStackStartsAtCaller(t *testing.T) {
	for name, err := range map[string]error{
		"New":    New("x"),
		"Errorf": Errorf("x"),
		"Wrap":   Wrap(errors.New("x"), "y"),
	} {
		e, _ := From(err)
		for f := range e.Stack() {
			if !strings.HasSuffix(f.Function, "TestStackStartsAtCaller") {
				t.Errorf("%s: first frame = %q", name, f.Function)
			}
			break
		}
	}
}

func TestFormat(t *testing.T) {
	err := New("boom", Code.Attr("c1"), slog.String("k", "v"))
	if got := fmt.Sprintf("%v|%s|%q|%d", err, err, err, err); got != `boom|boom|"boom"|%!d(*errs.Error=boom)` {
		t.Errorf("format = %q", got)
	}
	verbose := fmt.Sprintf("%+v", err)
	for _, want := range []string{"boom", "\ncode: c1", "\nk: v", "--- stack ---", "TestFormat"} {
		if !strings.Contains(verbose, want) {
			t.Errorf("%%+v missing %q in:\n%s", want, verbose)
		}
	}
}

func TestLogValue(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	logger.Error("failed", "err", Wrap(New("boom", Code.Attr("c1")), "auth", userID.Attr(7)))
	out := buf.String()
	for _, want := range []string{`err.message="auth: boom"`, "err.user_id=7", "err.code=c1", "err.time=", "err.stacktrace="} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q in %s", want, out)
		}
	}
}

func TestRecover(t *testing.T) {
	if err := Recover(func() {}); err != nil {
		t.Fatalf("Recover without panic = %v", err)
	}
	err := Recover(func() { panic(fs.ErrClosed) }, Code.Attr("PANIC"))
	if !errors.Is(err, fs.ErrClosed) || err.Error() != "panic: file already closed" {
		t.Fatalf("Recover(error) = %v", err)
	}
	if code, _ := Code.From(err); code != "PANIC" {
		t.Errorf("Recover attributes missing: %q", code)
	}
	if !strings.Contains(fmt.Sprintf("%+v", err), "TestRecover") {
		t.Errorf("Recover stack missing the panicking frame: %+v", err)
	}
	if err := Recover(func() { panic("oops") }); err == nil || err.Error() != "panic: oops" {
		t.Fatalf("Recover(string) = %v", err)
	}
}

var sinkError error

func BenchmarkCreate(b *testing.B) {
	base := errors.New("not found")
	b.Run("errors.New", func(b *testing.B) {
		for b.Loop() {
			sinkError = errors.New("not found")
		}
	})
	b.Run("fmt.Errorf", func(b *testing.B) {
		for b.Loop() {
			sinkError = fmt.Errorf("find user %d: %w", 42, base)
		}
	})
	b.Run("New", func(b *testing.B) {
		for b.Loop() {
			sinkError = New("not found")
		}
	})
	b.Run("Wrap+2attrs", func(b *testing.B) {
		for b.Loop() {
			sinkError = Wrap(base, "find user", Code.Attr("USER_NOT_FOUND"), userID.Attr(42))
		}
	})
	inner := New("not found")
	b.Run("Wrap(*Error)", func(b *testing.B) {
		for b.Loop() {
			sinkError = Wrap(inner, "find user")
		}
	})
}

func BenchmarkInspect(b *testing.B) {
	err := Wrap(Wrap(New("db", Code.Attr("X"), userID.Attr(1)), "repo"), "handler", slog.String("route", "/u"))
	b.Run("Key.From", func(b *testing.B) {
		for b.Loop() {
			_, _ = userID.From(err)
		}
	})
	b.Run("Attrs", func(b *testing.B) {
		e, _ := From(err)
		for b.Loop() {
			_ = e.Attrs()
		}
	})
	b.Run("Error", func(b *testing.B) {
		for b.Loop() {
			_ = err.Error()
		}
	})
}

func BenchmarkLog(b *testing.B) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	err := Wrap(New("db", Code.Attr("X")), "handler", userID.Attr(42))
	for b.Loop() {
		logger.Error("request failed", "err", err)
	}
}

func TestAttrsWithoutAttributes(t *testing.T) {
	e, _ := From(Wrap(New("x"), "y"))
	if attrs := e.Attrs(); attrs != nil {
		t.Fatalf("Attrs = %v, want nil", attrs)
	}
}

func TestJoinBranches(t *testing.T) {
	left := New("left", Code.Attr("LEFT"), slog.String("only_left", "l"))
	right := New("right", Code.Attr("RIGHT"), userID.Attr(7))
	joined := errors.Join(left, errors.New("plain"), right)
	for name, err := range map[string]error{
		"Join":         joined,
		"Wrap(Join)":   Wrap(joined, "batch"),
		"Errorf %w %w": fmt.Errorf("batch: %w, %w", left, right),
	} {
		// Depth-first pre-order: left comes before right, so right is
		// further in.
		if code, _ := Code.From(err); code != "RIGHT" {
			t.Errorf("%s: Code.From = %q, want the later branch", name, code)
		}
		if code, _ := Code.Outer(err); code != "LEFT" {
			t.Errorf("%s: Code.Outer = %q, want the earlier branch", name, code)
		}
		if id, ok := userID.From(err); !ok || id != 7 {
			t.Errorf("%s: userID.From = %d, %v; the second branch must be searched", name, id, ok)
		}
		if id, ok := userID.Outer(err); !ok || id != 7 {
			t.Errorf("%s: userID.Outer = %d, %v", name, id, ok)
		}
	}

	e, _ := From(Wrap(joined, "batch", slog.String("route", "/b")))
	var keys []string
	for _, a := range e.Attrs() {
		keys = append(keys, a.Key+"="+a.Value.String())
	}
	if got, want := strings.Join(keys, " "), "route=/b code=RIGHT only_left=l user_id=7"; got != want {
		t.Errorf("Attrs = %s, want %s", got, want)
	}
	if !e.Time().Equal(mustFrom(t, right).Time()) {
		t.Error("Time must come from the last error with a stack trace in pre-order")
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Error("failed", "err", e)
	if out := buf.String(); !strings.Contains(out, "err.user_id=7") || !strings.Contains(out, "err.only_left=l") {
		t.Errorf("log of a joined error = %s", out)
	}
}

func mustFrom(t *testing.T, err error) *Error {
	t.Helper()
	e, ok := From(err)
	if !ok {
		t.Fatalf("From(%v) found no *Error", err)
	}
	return e
}

func TestJoinNested(t *testing.T) {
	// Pre-order of Wrap(Join(Wrap(a), b)) is outer, wrapA, a, b.
	a := New("a", Code.Attr("A"))
	b := New("b", Code.Attr("B"))
	err := Wrap(errors.Join(Wrap(a, "wrap a", Code.Attr("WRAP_A")), b), "outer")
	if code, _ := Code.From(err); code != "B" {
		t.Errorf("Code.From = %q, want B", code)
	}
	if code, _ := Code.Outer(err); code != "WRAP_A" {
		t.Errorf("Code.Outer = %q, want WRAP_A", code)
	}
	if got := mustFrom(t, err).Time(); !got.Equal(mustFrom(t, b).Time()) {
		t.Errorf("Time = %v, want the time of b", got)
	}
}

func TestDeepChain(t *testing.T) {
	// Deeper than the inline buffer: still correct, just allocating.
	err := New("root", Code.Attr("ROOT"))
	for i := range 3 * maxInlineChain {
		err = Wrap(err, "layer", slog.Int("depth", i))
		err = errors.Join(err)
	}
	if code, _ := Code.From(err); code != "ROOT" {
		t.Errorf("Code.From = %q", code)
	}
	if depth, _ := Key[int64]("depth").Outer(err); depth != 3*maxInlineChain-1 {
		t.Errorf("depth = %d", depth)
	}
}

func TestWrapSkipsRedundantStack(t *testing.T) {
	inner := New("db")
	for name, err := range map[string]error{
		"Wrap":       Wrap(inner, "repo"),
		"Errorf":     Errorf("repo: %w", inner),
		"Wrap(Join)": Wrap(errors.Join(errors.New("x"), inner), "repo"),
	} {
		e := mustFrom(t, err)
		if e.stack != nil || !e.time.IsZero() {
			t.Errorf("%s captured a stack although its cause has one", name)
		}
		if !e.Time().Equal(mustFrom(t, inner).Time()) {
			t.Errorf("%s: Time must still report the inner error", name)
		}
		if !strings.Contains(fmt.Sprintf("%+v", err), "TestWrapSkipsRedundantStack") {
			t.Errorf("%s: %%+v lost the stack trace", name)
		}
	}
	// A sentinel has no stack trace, so the Wrap is the only error that can
	// report one.
	for name, err := range map[string]error{
		"Wrap(Sentinel)":          Wrap(errSentinel, "verify"),
		"Wrap(Errorf(Sentinel))":  Wrap(fmt.Errorf("x: %w", errSentinel), "verify"),
		"Wrap(Join(Sentinel, x))": Wrap(errors.Join(errSentinel, errors.New("x")), "verify"),
	} {
		e := mustFrom(t, err)
		if e.stack == nil || e.Time().IsZero() {
			t.Errorf("%s must capture a stack trace", name)
		}
	}
}

func TestInspectDoesNotAllocate(t *testing.T) {
	err := Wrap(Wrap(New("db", Code.Attr("X"), userID.Attr(1)), "repo"), "handler", slog.String("route", "/u"))
	joined := Wrap(errors.Join(New("a", userID.Attr(1)), New("b", Code.Attr("B"))), "batch")
	for name, err := range map[string]error{"chain": err, "join": joined} {
		if n := testing.AllocsPerRun(100, func() { _, _ = userID.From(err); _, _ = Code.Outer(err) }); n != 0 {
			t.Errorf("%s: Key lookups allocate %v times", name, n)
		}
	}
}
