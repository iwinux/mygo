// Package relay is a Rust native module that echo uses: the example's
// module dependencies, and how a value crosses from one Rust module to
// another.
package relay

// Relay makes values for other modules.
//
//mygo:native
type Relay interface {
	// Value returns a Value named name with n.
	Value(name string, n int) Value
}

// Value is a named number.
type Value struct {
	Name string
	N    int
}
