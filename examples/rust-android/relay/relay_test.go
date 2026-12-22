package relay_test

import (
	"os"
	"testing"

	"github.com/egoist/mygo/examples/rust-android/relay"
)

// relay makes the module's implementation, which `mygo native build
// -target host examples/rust-android` builds; without it, the test is
// skipped.
func relayImpl(t *testing.T) relay.Relay {
	t.Helper()
	r, err := relay.NewRelay()
	if err != nil {
		if os.Getenv("MYGO_NATIVE_TESTS") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	return r
}

func TestRelay(t *testing.T) {
	r := relayImpl(t)
	if got := r.Value("answer", 41); got != (relay.Value{Name: "answer", N: 41}) {
		t.Fatalf("Value = %+v", got)
	}
}
