package echo_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/examples/rust-android/echo"
	"github.com/egoist/mygo/examples/rust-android/relay"
	"github.com/egoist/mygo/native"
)

// echo makes the module's implementation, which `mygo native build
// -target host examples/rust-android/echo` builds; without it, the test
// is skipped.
func echoImpl(t *testing.T) echo.Echo {
	t.Helper()
	e, err := echo.NewEcho()
	if err != nil {
		if os.Getenv("MYGO_NATIVE_TESTS") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	return e
}

func TestEcho(t *testing.T) {
	e := echoImpl(t)
	if got := e.Add(40, 2); got != 42 {
		t.Fatalf("Add = %d", got)
	}
	var got []string
	if n := e.Each([]string{"a", "b", "c"}, func(w string, i int) { got = append(got, w+string(rune('0'+i))) }); n != 3 {
		t.Fatalf("Each = %d", n)
	}
	native.Flush()
	if strings.Join(got, ",") != "a0,b1,c2" {
		t.Fatalf("Each called f with %v", got)
	}
	if sum, err := e.Ask([]int{1, 2, 3}, func(n int) (int, error) { return 2 * n, nil }); err != nil || sum != 12 {
		t.Fatalf("Ask = %d, %v", sum, err)
	}
	c, err := e.Counter(10)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := c.Next(), c.Next(); a != 10 || b != 11 {
		t.Fatalf("Next = %d, %d", a, b)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	var ns []int
	for n, err := range e.Count(context.Background(), 5, -1) {
		if err != nil {
			t.Fatal(err)
		}
		ns = append(ns, n)
	}
	if !slices.Equal(ns, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("Count = %v", ns)
	}
	if err := e.Fail("named"); !errors.Is(err, echo.ErrNamed) {
		t.Fatalf("Fail(named) = %v", err)
	}
	if err := e.Fail("unsupported"); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Fail(unsupported) = %v", err)
	}
	if got := e.FromRelay(relay.Value{Name: "answer", N: 41}); got != 42 {
		t.Fatalf("FromRelay = %d, want 42", got)
	}
}
