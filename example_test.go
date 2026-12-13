package errs_test

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"github.com/luminyra/errs"
)

func Example() {
	const orderID errs.Key[int] = "order_id"
	err := errs.Wrap(fs.ErrNotExist, "find order", errs.Code.Attr("ORDER_NOT_FOUND"), orderID.Attr(42), errs.Public.Attr("Order not found."))
	err = errs.Wrap(err, "get order", slog.String("route", "/orders/{id}"))

	code, _ := errs.Code.From(err)
	id, _ := orderID.From(err)
	fmt.Println(err)
	public, _ := errs.Public.From(err)
	fmt.Println(errors.Is(err, fs.ErrNotExist), code, id, public)
	// Output:
	// get order: find order: file does not exist
	// true ORDER_NOT_FOUND 42 Order not found.
}

func ExampleError_Attrs() {
	inner := errs.New("query failed", slog.String("table", "orders"), slog.Int("attempt", 1))
	outer := errs.Wrap(inner, "load orders", slog.Int("attempt", 3))

	if e, ok := errs.From(outer); ok {
		for _, a := range e.Attrs() {
			fmt.Println(a)
		}
	}
	// Output:
	// attempt=1
	// table=orders
}

func ExampleError_LogValue() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey || a.Key == "stacktrace" {
				return slog.Attr{} // keep the example output stable
			}
			return a
		},
	}))

	logger.Error("request failed", "err", errs.New("timeout", errs.Code.Attr("UPSTREAM_TIMEOUT")))
	// Output: level=ERROR msg="request failed" err.message=timeout err.code=UPSTREAM_TIMEOUT
}

func ExampleRecover() {
	err := errs.Recover(func() {
		var counts map[string]int
		counts["SKU-TEA"]++
	}, errs.Code.Attr("INVENTORY_PANIC"))

	code, _ := errs.Code.From(err)
	fmt.Println(err, code)
	// Output: panic: assignment to entry in nil map INVENTORY_PANIC
}

func ExampleKey_Outer() {
	// A repository sets a public message; the API boundary replaces it.
	err := errs.New("no rows", errs.Public.Attr("Order not found."))
	err = errs.Wrap(err, "reserve stock", errs.Public.Attr("The order can no longer be changed."))

	inner, _ := errs.Public.From(err)
	outer, _ := errs.Public.Outer(err)
	fmt.Println(inner)
	fmt.Println(outer)
	// Output:
	// Order not found.
	// The order can no longer be changed.
}

var ErrOrderNotFound = errs.Sentinel("order not found", errs.Code.Attr("ORDER_NOT_FOUND"))

func ExampleSentinel() {
	// Wrap the sentinel where it is returned to record when and where.
	err := errs.Wrap(ErrOrderNotFound, "load order")

	e, _ := errs.From(err)
	code, _ := errs.Code.From(err)
	fmt.Println(err, errors.Is(err, ErrOrderNotFound), code, !e.Time().IsZero())
	// Output: load order: order not found true ORDER_NOT_FOUND true
}
