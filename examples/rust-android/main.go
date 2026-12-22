// Rust-android runs native modules implemented in Rust on every platform
// and in an Android app: the module echo (its Rust crate in echo/rust,
// which depends on the relay module) checks a plain call, a callback into
// Go, an object with a method, a stream, an error, a value from relay and
// a main-thread method, logs `rust-android: PASS` or `rust-android: FAIL`
// with each check, and shows the result in its window.
//
//	go run ./cmd/mygo dev examples/rust-android
//	go run ./cmd/mygo build -debug -platform android examples/rust-android
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/examples/rust-android/echo"
	"github.com/egoist/mygo/examples/rust-android/relay"
	"github.com/egoist/mygo/native"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func main() {
	result := ui.NewSignal("running")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:  "Rust on Android",
			Width:  320,
			Height: 160,
			Content: ui.View(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24)).Children(func() {
					ui.Text(func() string { return "rust-android: " + result.Get() }).Style(s.FontSize(20))
				})
			}),
		})
		go func() {
			status := "PASS"
			if run() {
				status = "FAIL"
			}
			mygo.RunOnMain(func() { result.Set(status) })
			log.Printf("rust-android: %s", status)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// run runs the checks, logs each, and reports whether one failed.
func run() bool {
	failed := false
	check := func(name string, fn func() error) {
		if err := fn(); err != nil {
			failed = true
			log.Printf("rust-android: --- FAIL: %s: %v", name, err)
		} else {
			log.Printf("rust-android: --- ok: %s", name)
		}
	}
	e, err := echo.NewEcho()
	if err != nil {
		log.Printf("rust-android: --- FAIL: NewEcho: %v", err)
		return true
	}
	check("plain", func() error {
		if got := e.Add(40, 2); got != 42 {
			return fmt.Errorf("Add = %d, want 42", got)
		}
		return nil
	})
	check("callback", func() error {
		var mu sync.Mutex
		var got []string
		n := e.Each([]string{"a", "b", "c"}, func(word string, i int) {
			mu.Lock()
			got = append(got, fmt.Sprintf("%s%d", word, i))
			mu.Unlock()
		})
		native.Flush()
		mu.Lock()
		words := slices.Clone(got)
		mu.Unlock()
		if n != 3 || strings.Join(words, ",") != "a0,b1,c2" {
			return fmt.Errorf("Each = %d, %v", n, words)
		}
		sum, err := e.Ask([]int{1, 2, 3}, func(n int) (int, error) { return 2 * n, nil })
		if err != nil || sum != 12 {
			return fmt.Errorf("Ask = %d, %v", sum, err)
		}
		return nil
	})
	check("object", func() error {
		c, err := e.Counter(10)
		if err != nil {
			return err
		}
		defer c.Close()
		if a, b := c.Next(), c.Next(); a != 10 || b != 11 {
			return fmt.Errorf("Next = %d, %d, want 10, 11", a, b)
		}
		return nil
	})
	check("stream", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var got []int
		for n, err := range e.Count(ctx, 5, -1) {
			if err != nil {
				return err
			}
			got = append(got, n)
		}
		if !slices.Equal(got, []int{0, 1, 2, 3, 4}) {
			return fmt.Errorf("Count = %v", got)
		}
		return nil
	})
	check("error", func() error {
		if err := e.Fail("named"); !errors.Is(err, echo.ErrNamed) {
			return fmt.Errorf("Fail(named) = %v", err)
		}
		if err := e.Fail("unsupported"); !errors.Is(err, errors.ErrUnsupported) {
			return fmt.Errorf("Fail(unsupported) = %v", err)
		}
		if err := e.Fail(""); err != nil {
			return fmt.Errorf("Fail(\"\") = %v", err)
		}
		return nil
	})
	check("deps", func() error {
		// Echo's dependency, relay, loaded with it above.
		r, err := relay.NewRelay()
		if err != nil {
			return err
		}
		if got := e.FromRelay(r.Value("answer", 41)); got != 42 {
			return fmt.Errorf("FromRelay = %d, want 42", got)
		}
		return nil
	})
	check("mainthread", func() error {
		if !e.OnUIThread() {
			return errors.New("OnUIThread: not on the UI thread")
		}
		return nil
	})
	return failed
}
