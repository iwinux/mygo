//go:build !js

package mygo

import "testing"

func TestOnDayChanged(t *testing.T) {
	var told int
	var onMainThread bool
	off := App.OnDayChanged(func() {
		told++
		onMainThread = isMainThread()
	})
	defer off()

	onMain(func() { fb.EmitDayChanged() })
	if told != 1 || !onMainThread {
		t.Fatalf("told %d times, on the main thread: %v; want once, on it", told, onMainThread)
	}

	off()
	off() // once
	onMain(func() { fb.EmitDayChanged() })
	if told != 1 {
		t.Errorf("told %d times after off, want 1", told)
	}
}
