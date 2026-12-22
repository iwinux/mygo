package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// textTester is a text input holding "hello world", 300 wide.
func textTester(t *testing.T) (*Tester, *Signal[string]) {
	t.Helper()
	v := NewSignal("hello world")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			TextInput(v).Label("Note").Style(style.Width(300))
		})
	}, 400, 200)
	return tt, v
}

// selected returns the selection of the focused input, in runes.
func selected(tt *Tester) (int, int) {
	in := tt.TextInputState()
	return in.Start, in.End
}

// TestTouchTextHandles: a finger held on a word chooses it, with the
// system's edit menu over it; a finger on a handle drags its end, with
// the magnifier, and the menu shows again as it lifts; keys typed take
// the menu away.
func TestTouchTextHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	// On "world", past the middle.
	at := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
	tt.FingerDown(at)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(at)
	tt.Frame()
	if a, b := selected(tt); a != 6 || b != 11 {
		t.Fatalf("held on world: selected %d to %d", a, b)
	}
	menu, _ := tt.EditMenu()
	if !slices.Contains(menu, "copy") || !slices.Contains(menu, "cut") {
		t.Fatalf("the edit menu shows %q", menu)
	}
	f := tt.e.touch.(*fingers)
	_, start, end, _, ok := f.handles()
	if !ok {
		t.Fatal("no handles show")
	}
	// iOS's knob at the end of the selection, below its line.
	knob := tt.Image().RGBAAt(int(end.X), int(end.Y+end.H+4))
	if accent := tt.e.theme.Resolve(tt.e.theme.Accent); knob.R != accent.R || knob.G != accent.G || knob.B != accent.B {
		t.Errorf("the end's knob shows %v, not the accent %v", knob, accent)
	}
	// The end handle, dragged back to before "world"'s second letter.
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("a finger landing leaves the edit menu")
	}
	to := Point{float32(start.X) + (float32(end.X-start.X))/5 + 1, from.Y}
	tt.FingerMove(Point{(from.X + to.X) / 2, from.Y})
	tt.FingerMove(to)
	if a, b := selected(tt); a != 6 || b >= 11 || b <= 6 {
		t.Errorf("the end dragged: selected %d to %d", a, b)
	}
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the handle moves")
	}
	tt.FingerUp(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays as the finger lifts")
	}
	if menu, _ := tt.EditMenu(); menu == nil {
		t.Error("no edit menu as the finger lifts off the handle")
	}
	tt.Type("X")
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("typing leaves the edit menu")
	}
}

// A tap on the text input that has the focus asks for the on-screen
// keyboard again, which the user may have dismissed (Android's Back)
// while the input kept the focus; a tap that brings the focus asks as
// the focus does.
func TestTouchTextTapAgainShowsKeyboard(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	// Apart, so the second tap misses the caret's handle the first shows.
	tap := func(x float32) {
		t.Helper()
		at := Point{r.X + x, r.Y + r.H/2}
		tt.FingerDown(at)
		tt.FingerUp(at)
		tt.Advance(400 * time.Millisecond)
	}
	tap(10)
	in := tt.TextInputState()
	if !in.Active {
		t.Fatal("a tap did not focus the input")
	}
	first := in.ShowKeyboard
	tap(200)
	if got := tt.TextInputState().ShowKeyboard; got == first {
		t.Fatalf("a tap on the focused input left ShowKeyboard at %d", got)
	}
}

// A tap on a caret or selection handle of the focused text input asks for
// the on-screen keyboard again, which the user may have dismissed while the
// input kept the focus, as a tap anywhere else on it does.
func TestTouchTextTapHandleShowsKeyboard(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	t.Run("caret handle", func(t *testing.T) {
		tt, _ := textTester(t)
		r := box(t, tt, "Note")
		tap := func(p Point) {
			t.Helper()
			tt.FingerDown(p)
			tt.Advance(50 * time.Millisecond)
			tt.FingerUp(p)
			tt.Advance(16 * time.Millisecond)
		}
		tap(Point{r.X + 10, r.Y + r.H/2})
		tap(Point{r.X + r.W/2, r.Y + r.H/2})
		f := tt.e.touch.(*fingers)
		_, _, end, _, ok := f.handles()
		if !ok || !f.caretHandle() {
			t.Fatalf("after placing the caret: handles %v, caret handle %v", ok, f.caretHandle())
		}
		at := Point{float32(end.X), float32(end.Y + end.H + 9)}
		if h := f.handleAt(at.X, at.Y); h != handleCaret {
			t.Fatalf("a finger at %v takes handle %d, want the caret's", at, h)
		}
		before := tt.TextInputState().ShowKeyboard
		tap(at)
		if got := tt.TextInputState().ShowKeyboard; got == before {
			t.Errorf("a tap on the caret's handle left ShowKeyboard at %d", got)
		}
	})
	t.Run("selection handle", func(t *testing.T) {
		tt, _ := textTester(t)
		r := box(t, tt, "Note")
		at := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		f := tt.e.touch.(*fingers)
		_, _, end, _, ok := f.handles()
		if !ok {
			t.Fatal("no handles after holding a word")
		}
		hp := Point{float32(end.X), float32(end.Y + end.H)}
		if h := f.handleAt(hp.X, hp.Y); h != handleEnd {
			t.Fatalf("a finger at %v takes handle %d, want the selection's end", hp, h)
		}
		before := tt.TextInputState().ShowKeyboard
		tt.FingerDown(hp)
		tt.FingerUp(hp)
		tt.Advance(16 * time.Millisecond)
		if got := tt.TextInputState().ShowKeyboard; got == before {
			t.Errorf("a tap on a selection handle left ShowKeyboard at %d", got)
		}
	})
}

// A cancelled handle drag asks for no keyboard, as a drag that moves does.
func TestTouchTextCancelledHandleAsksNoKeyboard(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	tap := func(p Point) {
		tt.FingerDown(p)
		tt.Advance(50 * time.Millisecond)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}
	tap(Point{r.X + 10, r.Y + r.H/2})
	tap(Point{r.X + r.W/2, r.Y + r.H/2})
	f := tt.e.touch.(*fingers)
	_, _, end, _, ok := f.handles()
	if !ok || !f.caretHandle() {
		t.Fatalf("after placing the caret: handles %v, caret handle %v", ok, f.caretHandle())
	}
	at := Point{float32(end.X), float32(end.Y + end.H + 9)}
	before := tt.TextInputState().ShowKeyboard
	tt.FingerDown(at)
	tt.FingerCancel()
	tt.Advance(16 * time.Millisecond)
	if got := tt.TextInputState().ShowKeyboard; got != before {
		t.Errorf("a cancelled handle drag left ShowKeyboard at %d, was %d", got, before)
	}
}

// TestTouchTextTapCaret: a tap places the caret; another on it shows the
// edit menu, and one more takes it away. On Android, the caret has a
// handle for a while.
func TestTouchTextTapCaret(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	tap := func(p Point) {
		t.Helper()
		tt.FingerDown(p)
		tt.Advance(50 * time.Millisecond)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}
	p := Point{r.X + r.W - 10, r.Y + r.H/2}
	tap(p)
	if a, b := selected(tt); a != 11 || b != 11 {
		t.Fatalf("a tap at the end: %d to %d", a, b)
	}
	f := tt.e.touch.(*fingers)
	if menu, _ := tt.EditMenu(); menu != nil || !f.caretHandle() {
		t.Errorf("a first tap: menu %q, caret handle %v", menu, f.caretHandle())
	}
	tap(p)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "paste") && !slices.Contains(menu, "selectAll") {
		t.Errorf("a tap on the caret shows %q", menu)
	}
	tap(p)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("a tap with the menu showing leaves %q", menu)
	}
	tt.Advance(5 * time.Second)
	if f.caretHandle() {
		t.Error("the caret's handle stays")
	}
}

// TestTouchTextMagnifierOnLine: the magnifier a finger drags a caret or
// selection handle with shows the line the caret or handle is on, centred
// there, not the finger below it.
func TestTouchTextMagnifierOnLine(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	t.Run("selection handles", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			held int
		}{{"end handle", handleEnd}, {"start handle", handleStart}} {
			t.Run(tc.name, func(t *testing.T) {
				tt, _ := textTester(t)
				r := box(t, tt, "Note")
				at := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
				tt.FingerDown(at)
				tt.Advance(600 * time.Millisecond)
				tt.FingerUp(at)
				tt.Frame()
				f := tt.e.touch.(*fingers)
				_, start, end, _, ok := f.handles()
				if !ok {
					t.Fatal("no handles after holding a word")
				}
				from, wantHandle := Point{float32(end.X), float32(end.Y + end.H)}, handleEnd
				if tc.held == handleStart {
					from, wantHandle = Point{float32(start.X), float32(start.Y + start.H)}, handleStart
				}
				if h := f.handleAt(from.X, from.Y); h != wantHandle {
					t.Fatalf("a finger at %v takes handle %d, want %d", from, h, wantHandle)
				}
				to := Point{from.X - 20, from.Y}
				tt.FingerDown(from)
				tt.FingerMove(Point{(from.X + to.X) / 2, from.Y})
				tt.FingerMove(to)
				_, a, b, _, ok := f.handles()
				if !ok {
					t.Fatal("no handles as the handle drags")
				}
				want := Point{float32(b.X), float32(b.Y + b.H/2)}
				if tc.held == handleStart {
					want = Point{float32(a.X), float32(a.Y + a.H/2)}
				}
				mag, ok := tt.Magnifier()
				if !ok {
					t.Fatal("no magnifier as the handle drags")
				}
				if abs32(mag.X-want.X) > 0.01 || abs32(mag.Y-want.Y) > 0.01 {
					t.Errorf("magnifier at %v, want the handle's line at %v (finger %v)", mag, want, to)
				}
				tt.FingerUp(to)
				tt.Frame()
			})
		}
	})
	t.Run("caret handle", func(t *testing.T) {
		withOverscroll(t, overscrollStretch)
		tt, _ := textTester(t)
		r := box(t, tt, "Note")
		tap := func(p Point) {
			tt.FingerDown(p)
			tt.Advance(50 * time.Millisecond)
			tt.FingerUp(p)
			tt.Advance(16 * time.Millisecond)
		}
		tap(Point{r.X + 10, r.Y + r.H/2})
		tap(Point{r.X + r.W/2, r.Y + r.H/2})
		f := tt.e.touch.(*fingers)
		_, _, end, _, ok := f.handles()
		if !ok || !f.caretHandle() {
			t.Fatalf("after placing the caret: handles %v, caret handle %v", ok, f.caretHandle())
		}
		from := Point{float32(end.X), float32(end.Y + end.H + 9)}
		to := Point{from.X + 10, from.Y}
		tt.FingerDown(from)
		tt.FingerMove(to)
		_, _, end, _, ok = f.handles()
		if !ok {
			t.Fatal("no caret as its handle drags")
		}
		want := Point{float32(end.X), float32(end.Y + end.H/2)}
		mag, ok := tt.Magnifier()
		if !ok {
			t.Fatal("no magnifier as the caret's handle drags")
		}
		if abs32(mag.X-want.X) > 0.01 || abs32(mag.Y-want.Y) > 0.01 {
			t.Errorf("caret handle: magnifier at %v, want its line at %v (finger %v)", mag, want, to)
		}
		tt.FingerUp(to)
		tt.Frame()
	})
}

// When the caret scrolled out from under a finger dragging its handle, the
// magnifier follows the finger as it did before, rather than freezing.
func TestTouchTextMagnifierFollowsFingerOutOfView(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	v := NewSignal(strings.Repeat("alpha beta gamma\n", 60))
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			TextArea(v).Label("Note").Style(style.Width(300), style.Height(100))
		})
	}, 400, 500)
	r := box(t, tt, "Note")
	at := Point{r.X + 40, r.Y + 30}
	tt.FingerDown(at)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(at)
	tt.Frame()
	f := tt.e.touch.(*fingers)
	_, _, end, _, ok := f.handles()
	if !ok {
		t.Fatal("no handles after holding a word")
	}
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	tt.FingerMove(Point{X: from.X, Y: from.Y + 20})
	if _, _, _, _, ok := f.handles(); !ok {
		t.Fatal("the handles left the view too soon")
	}
	to := Point{X: from.X, Y: from.Y + 150}
	tt.FingerMove(to)
	if _, _, _, _, ok := f.handles(); ok {
		t.Fatal("the handles stayed in view as the finger dragged past it")
	}
	mag, ok := tt.Magnifier()
	if !ok {
		t.Fatal("no magnifier past the input")
	}
	if abs32(mag.X-to.X) > 0.01 || abs32(mag.Y-to.Y) > 0.01 {
		t.Errorf("magnifier at %v, want the finger %v", mag, to)
	}
	tt.FingerUp(to)
	tt.Frame()
}

// TestTouchTextMagnifierInScrolledAndRTLText: the magnifier shows the line
// in a scrolled text area and in a right-to-left view as it does elsewhere.
func TestTouchTextMagnifierInScrolledAndRTLText(t *testing.T) {
	t.Run("scrolled input", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		v := NewSignal(strings.Repeat("alpha beta gamma\n", 60))
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				TextArea(v).Label("Note").Style(style.Width(300), style.Height(100))
			})
		}, 400, 300)
		r := box(t, tt, "Note")
		tt.Scroll(Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 250)
		tt.Frame()
		at := Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		f := tt.e.touch.(*fingers)
		_, _, end, sel, ok := f.handles()
		if !ok || sel.Start == sel.End {
			t.Fatalf("after holding scrolled text: handles %v, selection %v", ok, sel)
		}
		from := Point{float32(end.X), float32(end.Y + end.H)}
		to := Point{X: from.X - 8, Y: from.Y}
		tt.FingerDown(from)
		tt.FingerMove(to)
		_, _, end, _, ok = f.handles()
		if !ok {
			t.Fatal("no handle as the scrolled selection drags")
		}
		want := Point{float32(end.X), float32(end.Y + end.H/2)}
		mag, ok := tt.Magnifier()
		if !ok {
			t.Fatal("no magnifier in the scrolled text")
		}
		if abs32(mag.X-want.X) > 0.01 || abs32(mag.Y-want.Y) > 0.01 {
			t.Errorf("scrolled: magnifier at %v, want the handle's line at %v", mag, want)
		}
		tt.FingerUp(to)
		tt.Frame()
	})
	t.Run("right to left", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		v := NewSignal("hello world")
		tt := NewTester(func() {
			Column().Direction(RightToLeft).Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				TextInput(v).Label("Note").Style(style.Width(300))
			})
		}, 400, 200)
		r := box(t, tt, "Note")
		tap := func(p Point) {
			tt.FingerDown(p)
			tt.Advance(50 * time.Millisecond)
			tt.FingerUp(p)
			tt.Advance(16 * time.Millisecond)
		}
		tap(Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		c := tt.TextInputState().Client
		if c == nil {
			t.Fatal("no text client after focusing")
		}
		b, _, ok := c.BoundsForRange(platform.TextRange{Start: 6, End: 11})
		if !ok {
			t.Fatal("no bounds for world")
		}
		at := Point{X: float32(b.X + b.W/2), Y: float32(b.Y + b.H/2)}
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		f := tt.e.touch.(*fingers)
		_, _, end, sel, ok := f.handles()
		if !ok || sel.Start != 6 || sel.End != 11 {
			t.Fatalf("right to left, held on world: handles %v, selection %v", ok, sel)
		}
		from := Point{float32(end.X), float32(end.Y + end.H)}
		to := Point{X: from.X - 8, Y: from.Y}
		tt.FingerDown(from)
		tt.FingerMove(to)
		_, _, end, _, ok = f.handles()
		if !ok {
			t.Fatal("no handle as the right-to-left selection drags")
		}
		want := Point{float32(end.X), float32(end.Y + end.H/2)}
		mag, ok := tt.Magnifier()
		if !ok {
			t.Fatal("no magnifier right to left")
		}
		if abs32(mag.X-want.X) > 0.01 || abs32(mag.Y-want.Y) > 0.01 {
			t.Errorf("right to left: magnifier at %v, want the handle's line at %v", mag, want)
		}
		tt.FingerUp(to)
		tt.Frame()
	})
}

// TestTouchTextZoom: zoomed, the system's edit menu and magnifier show
// where the text is in the window, and the input method's client tells
// the window's places, as the window's DIPs are the zoom's times the
// content's.
func TestTouchTextZoom(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	type told struct {
		menu, magnifier, line, finger Point
		bounds                        Rect
		index                         int
	}
	at := func(z float32) told {
		t.Helper()
		tt, _ := textTester(t)
		tt.SetZoom(z)
		r := box(t, tt, "Note") // in the window's DIPs
		win := func(p Point) Point { return Point{p.X * z, p.Y * z} }
		// Held on "world".
		p := Point{r.X + r.W*0.75 - 100*z, r.Y + r.H/2}
		tt.FingerDown(p)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(p)
		tt.Frame()
		if a, b := selected(tt); a != 6 || b != 11 {
			t.Fatalf("zoomed %v, held on world: selected %d to %d", z, a, b)
		}
		var w told
		_, w.menu = tt.EditMenu()
		c := tt.TextInputState().Client
		b, _, ok := c.BoundsForRange(platform.TextRange{Start: 6, End: 6})
		if !ok {
			t.Fatalf("zoomed %v: no bounds", z)
		}
		w.bounds = Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}
		w.index, _ = c.IndexForPoint(b.X+1, b.Y+b.H/2)
		f := tt.e.touch.(*fingers)
		_, _, end, _, _ := f.handles()
		from := win(Point{float32(end.X), float32(end.Y + end.H)})
		tt.FingerDown(from)
		w.finger = Point{from.X - 10*z, from.Y}
		tt.FingerMove(Point{from.X - 5*z, from.Y})
		tt.FingerMove(w.finger)
		_, _, end, _, _ = f.handles()
		w.line = win(Point{float32(end.X), float32(end.Y + end.H/2)})
		w.magnifier, _ = tt.Magnifier()
		tt.FingerUp(w.finger)
		return w
	}
	a, b := at(1), at(2)
	if a.menu == (Point{}) || b.menu != (Point{2 * a.menu.X, 2 * a.menu.Y}) {
		t.Errorf("edit menu at %v zoomed 2 times, %v unzoomed", b.menu, a.menu)
	}
	if a.magnifier != a.line || b.magnifier != b.line || b.magnifier != (Point{2 * a.magnifier.X, 2 * a.magnifier.Y}) {
		t.Errorf("magnifier at %v on the handle's line at %v, %v on %v zoomed 2 times, want twice %v", b.magnifier, b.line, a.magnifier, a.line, a.magnifier)
	}
	if b.bounds != (Rect{2 * a.bounds.X, 2 * a.bounds.Y, 2 * a.bounds.W, 2 * a.bounds.H}) {
		t.Errorf("the client's bounds %v zoomed 2 times, %v unzoomed", b.bounds, a.bounds)
	}
	if a.index != 6 || b.index != 6 {
		t.Errorf("the client's index at the bounds: %d zoomed, %d unzoomed", b.index, a.index)
	}
}

// TestTouchPansSelectableText: a finger dragging over a text that can be
// selected, alone or in a Selectable container, pans what scrolls around
// it rather than selecting, also once it rested past the press delay, as
// before 1.0 (#3450); what the app gave OnPointer still follows it.
func TestTouchPansSelectableText(t *testing.T) {
	long := strings.Repeat("A line of text to drag a finger over. ", 200)
	cases := []struct {
		name  string
		body  func()
		still bool
	}{
		{"text", func() { Text(long).Selectable() }, false},
		{"column", func() { Column().Children(func() { Text(long) }).Selectable() }, false},
		{"rich text", func() {
			RichText(func() { Text(long); Link("a link", "https://example.com") }).Selectable()
		}, false},
		{"rich text in a column", func() {
			Column().Children(func() { RichText(func() { Text(long) }) }).Selectable()
		}, false},
		{"OnPointer", func() { Text(long).Selectable().OnPointer(func(PointerEvent) {}) }, true},
	}
	for _, c := range cases {
		for _, rest := range []time.Duration{0, 150 * time.Millisecond} {
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(c.body)
			}, 390, 760)
			tt.Frame()
			tt.FingerDown(Point{200, 500})
			tt.Advance(rest)
			for i := 1; i <= 20; i++ {
				tt.FingerMove(Point{200, 500 - float32(i)*15})
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(Point{200, 200})
			tt.Advance(16 * time.Millisecond)
			y, _ := scrollOf(tt, sv)
			if c.still && y != 0 {
				t.Errorf("%s, rested %v: scrolled %v, not following the finger", c.name, rest, y)
			} else if !c.still && y < 250 {
				t.Errorf("%s, rested %v: scrolled %v", c.name, rest, y)
			}
			tt.Close()
		}
	}
}

// TestTouchHoldSelectsWord: a finger held on a text that can be selected
// chooses the word under it, with the system's edit menu, as before 1.0.
func TestTouchHoldSelectsWord(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, name := range []string{"text", "column"} {
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
				if name == "text" {
					Text("alpha beta gamma").Selectable()
				} else {
					Column().Children(func() { Text("alpha beta gamma") }).Selectable()
				}
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		}, 390, 760)
		tt.Frame()
		r := box(t, tt, "alpha beta gamma")
		at := Point{r.X + r.W/2, r.Y + r.H/2} // on "beta"
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("%s: the edit menu shows %q", name, menu)
		}
		if !tt.Command("copy") || tt.Clipboard() != "beta" {
			t.Errorf("%s: held on beta, copied %q", name, tt.Clipboard())
		}
		tt.Close()
	}
}
