// Package echo is a native module implemented in Rust: plain calls, a
// callback into Go, an object with a method, a stream and an error, which
// run on every platform and in the Android app of examples/rust-android.
package echo

import (
	"context"
	"io"
	"iter"

	"github.com/egoist/mygo/examples/rust-android/relay"
	"github.com/egoist/mygo/native"
)

// Echo is implemented in Rust, in rust/.
//
//mygo:native
type Echo interface {
	// Add returns a + b.
	Add(a, b int) int
	// Each calls f with each word and its index, and returns how many
	// words it called it with.
	Each(words []string, f func(word string, i int)) int
	// Ask asks f for the double of each number, and returns their sum.
	Ask(ns []int, f func(n int) (int, error)) (int, error)
	// Counter makes a counter starting at n.
	Counter(n int) (Counter, error)
	// Count yields 0 to n-1, failing at fail when it is not -1.
	Count(ctx context.Context, n, fail int) iter.Seq2[int, error]
	// Fail throws the error named, or nothing for "".
	Fail(name string) error
	// FromRelay returns the number of a Value the relay module made, plus
	// one.
	FromRelay(v relay.Value) int
	// OnUIThread reports whether the method runs on Android's UI thread,
	// which it is marked to run on; elsewhere it reports true.
	//
	//mygo:mainthread
	OnUIThread() bool
}

// Counter counts.
type Counter interface {
	io.Closer
	// Next returns the count, then adds one.
	Next() int
}

// ErrNamed is the error Fail throws for "named".
var ErrNamed = native.NewError("named")
