package editor

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// What the app does to the selections between frames shows the caret for
// a whole blink, as a move by the keys does, however long the last frame
// is past.
func TestCodeEditorCaretShowsAfterTheAppMovesIt(t *testing.T) {
	for _, change := range []struct {
		name string
		do   func(st *State)
	}{
		{"set selections", func(st *State) { st.GoTo(Pos{Line: 1, Col: 2}) }},
		{"insert", func(st *State) { st.Insert("x") }},
	} {
		t.Run(change.name, func(t *testing.T) {
			for _, wait := range []time.Duration{blinkInterval - 10*time.Millisecond, blinkInterval * 3 / 2} {
				ct := newEditorTest(t, "", "|one\ntwo\nthree")
				tt := ct.tt
				tt.Advance(wait)
				change.do(ct.st)
				tt.Frame()
				shown := bytes.Clone(tt.Image().Pix)
				tt.Advance(blinkInterval - 20*time.Millisecond) // a frame is 16ms of the Tester
				if !bytes.Equal(tt.Image().Pix, shown) {
					t.Fatalf("%v after the first frame: the caret blinks off before a whole blink", wait)
				}
				tt.Advance(20 * time.Millisecond)
				if bytes.Equal(tt.Image().Pix, shown) {
					t.Fatalf("%v after the first frame: the caret does not blink off after a whole blink", wait)
				}
			}
		})
	}
}

// A focused editor's caret blinks for blinkFor, then stays shown so the
// window sleeps; input, a focus change or a cursor-shape switch restarts
// blinking for another blinkFor.
func TestCodeEditorCaretStopsBlinkingAfterIdle(t *testing.T) {
	ct := newEditorTest(t, "", "|package a\n")
	tt := ct.tt
	shown := bytes.Clone(tt.Image().Pix)

	// Blinks initially.
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("the caret did not blink off")
	}

	assertSettled := func(what string, wantShown []byte) {
		t.Helper()
		tt.Advance(blinkFor + time.Second)
		if !bytes.Equal(tt.Image().Pix, wantShown) {
			t.Fatalf("%s: the caret did not stay shown once blinking stopped", what)
		}
		if tt.FramePending() {
			t.Fatalf("%s: frame still pending after %v idle", what, blinkFor)
		}
		if d, ok := tt.NextTimer(); ok {
			t.Fatalf("%s: timer still armed (%v) after %v idle", what, d, blinkFor)
		}
		from := tt.Stats().Frames
		tt.Advance(10 * time.Second)
		if got := tt.Stats().Frames - from; got != 0 {
			t.Fatalf("%s: %d frames in 10 s after %v idle, want 0", what, got, blinkFor)
		}
	}

	assertSettled("initial focus", shown)

	// Moving the caret restarts blinking, then settles again.
	ct.key(0, ui.KeyRight)
	afterMove := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, afterMove) {
		t.Fatal("after idle: moving the caret did not restart blinking")
	}
	assertSettled("after key move", afterMove)

	// App-driven move restarts blinking, then settles again.
	ct.st.GoTo(Pos{Line: 0, Col: 0})
	tt.Frame()
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("after idle: GoTo did not restart blinking")
	}
	assertSettled("after GoTo", shown)

	// Losing and regaining focus restarts blinking, then settles again.
	tt.SetFocused(false)
	tt.SetFocused(true)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("after idle: refocusing did not restart blinking")
	}
	assertSettled("after refocus", shown)

	// Switching from CursorNone back to CursorBar after idle restarts blinking.
	ct.st.CursorShape = CursorNone
	tt.Frame()
	tt.Advance(blinkFor + time.Second)
	ct.st.CursorShape = CursorBar
	tt.Frame()
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("after idle with CursorNone: switching back to CursorBar did not restart blinking")
	}
	assertSettled("after CursorNone -> CursorBar", shown)
}

// Unmounting a focused editor while its caret is blinked off (without a
// blur firing first, as when a Show hides it) and mounting the same State
// again with focus shows the caret immediately and resumes blinking.
func TestCodeEditorRemountWhileBlinkOffShowsCaret(t *testing.T) {
	st := &State{Buffer: NewBuffer("one\ntwo\n")}
	shown := ui.NewSignal(true)
	var el ui.Element
	tt := newTester(func() {
		ui.Show(shown, func() {
			el = View(st).Style(fillStyle)
		}, func() {
			ui.Text("read view")
		})
	}, 400, 200)
	el.Focus()
	tt.Frame()
	if !st.Focused() {
		t.Fatal("editor did not take focus")
	}
	caretShown := bytes.Clone(tt.Image().Pix)

	// Advance into the blink-off phase and verify the caret hid.
	tt.Advance(blinkInterval)
	caretOff := bytes.Clone(tt.Image().Pix)
	if bytes.Equal(caretOff, caretShown) {
		t.Fatal("caret did not blink off")
	}

	// Hide the editor during the blink-off phase (no prior blur).
	shown.Set(false)
	tt.Frame()
	if st.Focused() {
		t.Error("unmounted editor still reports Focused() == true")
	}

	// Remount the same State and focus it again (as switching read -> edit).
	shown.Set(true)
	tt.Frame()
	el.Focus()
	tt.Frame()
	if !st.Focused() {
		t.Fatal("remounted editor did not take focus")
	}
	if !bytes.Equal(tt.Image().Pix, caretShown) {
		t.Error("caret stayed invisible after remount during blink-off phase")
	}
	// Blinking resumed too.
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, caretShown) {
		t.Error("caret did not resume blinking after remount")
	}

	// Unmounting during blink-on phase and remounting with focus also
	// resumes blinking (rather than freezing solid).
	tt.Advance(blinkInterval) // back to blink-on
	if !bytes.Equal(tt.Image().Pix, caretShown) {
		t.Fatal("caret did not blink back on")
	}
	shown.Set(false)
	tt.Frame()
	shown.Set(true)
	tt.Frame()
	// Without focusing, the remounted editor is unfocused and shows no bar caret.
	if st.Focused() {
		t.Fatal("remounted editor without Focus() reported Focused() == true")
	}
	if bytes.Equal(tt.Image().Pix, caretShown) {
		t.Fatal("unfocused remounted editor painted a bar caret")
	}
	el.Focus()
	tt.Frame()
	if !bytes.Equal(tt.Image().Pix, caretShown) {
		t.Fatal("caret did not show after remount from blink-on phase")
	}
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, caretShown) {
		t.Fatal("caret did not blink after remount from blink-on phase")
	}
}
