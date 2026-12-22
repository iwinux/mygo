package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// touchOptions is a window whose pointer is a finger's on a phone.
var touchOptions = TesterOptions{Preferences: Preferences{
	Pointer: PointerCoarse, AnyPointer: PointerCoarse, NoHover: true, NoAnyHover: true,
}}

// targetPoints returns points 23.5 DIPs from r's center around it: a
// target of at least 48×48 centered on r takes all of them.
func targetPoints(r Rect) []Point {
	const d = float32(23.5)
	c := r.Center()
	return []Point{
		{X: c.X - d, Y: c.Y}, {X: c.X + d, Y: c.Y},
		{X: c.X, Y: c.Y - d}, {X: c.X, Y: c.Y + d},
		{X: c.X - d, Y: c.Y - d}, {X: c.X + d, Y: c.Y - d},
		{X: c.X - d, Y: c.Y + d}, {X: c.X + d, Y: c.Y + d},
	}
}

// The buttons of an AlertDialog take a finger on a phone over at least
// 48×48 DIPs, keeping their visual size; on a desktop their hit area is
// the button alone.
func TestAlertDialogButtonsTouchTargets(t *testing.T) {
	view := func(open *Signal[bool], chosen *int) func() {
		return func() {
			AlertDialog(open, "Delete Notes?", "You can't undo this.",
				AlertButton{Label: "OK", OnClick: func() { *chosen++ }})
		}
	}
	var desktop Rect
	for _, phone := range []bool{false, true} {
		open, chosen := NewSignal(true), 0
		var opts TesterOptions
		if phone {
			opts = touchOptions
		}
		tt := NewTesterWith(view(open, &chosen), 400, 300, opts)
		tt.Advance(time.Second)
		r, ok := tt.Find("OK")
		if !ok {
			t.Fatal("no OK button")
		}
		if !phone {
			desktop = r
		}
		pts := targetPoints(r)
		tt.Close()
		for _, p := range pts {
			open, chosen := NewSignal(true), 0
			tt := NewTesterWith(view(open, &chosen), 400, 300, opts)
			tt.Advance(time.Second)
			tt.ClickAt(p)
			if phone || desktop.Contains(p) {
				if chosen != 1 || open.Peek() {
					t.Errorf("phone %v: a tap at %v: clicked %d, open %v; want it clicked", phone, p, chosen, open.Peek())
				}
			} else if chosen != 0 || !open.Peek() {
				t.Errorf("on a desktop %v clicked the button: clicked %d, open %v", p, chosen, open.Peek())
			}
			tt.Close()
		}
	}
}

// A Segmented's segments take a finger on a phone over at least 48×48
// DIPs, keeping their visual size; on a desktop their hit area is the
// segment alone.
func TestSegmentedTouchTargets(t *testing.T) {
	view := func(selected *Signal[int]) func() {
		return func() {
			Column().Style(style.Padding(80)).Children(func() {
				Segmented(selected, "A", "B").Label("view")
			})
		}
	}
	var desktop [2]Rect
	for _, phone := range []bool{false, true} {
		selected := NewSignal(1)
		var opts TesterOptions
		if phone {
			opts = touchOptions
		}
		tt := NewTesterWith(view(selected), 400, 300, opts)
		tt.Advance(time.Second)
		for i, label := range []string{"A", "B"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("no segment %q", label)
			}
			if !phone {
				desktop[i] = r
			}
			pts := targetPoints(r)
			c := r.Center()
			for _, p := range pts {
				offset := Point{X: p.X - c.X, Y: p.Y - c.Y}
				start, want := 1, 0
				if label == "B" {
					start, want = 0, 1
				}
				selected := NewSignal(start)
				tt := NewTesterWith(view(selected), 400, 300, opts)
				tt.Advance(time.Second)
				at := Point{X: r.Center().X + offset.X, Y: r.Center().Y + offset.Y}
				// The same layout makes the segment in each window.
				if rr, ok := tt.Find(label); ok {
					rc := rr.Center()
					at = Point{X: rc.X + offset.X, Y: rc.Y + offset.Y}
				}
				tt.ClickAt(at)
				if phone || desktop[i].Contains(at) {
					if got := selected.Peek(); got != want {
						t.Errorf("phone %v: segment %s: a tap at %v chose %d, want %d", phone, label, at, got, want)
					}
				} else if got := selected.Peek(); got != start {
					t.Errorf("on a desktop %v chose %d through segment %s, want %d", at, got, label, start)
				}
				tt.Close()
			}
		}
		tt.Close()
	}
}

// A window with the touch code linked, as on the js build, but a fine
// hovering pointer keeps desktop sizes and desktop hit areas.
func TestFinePointerWithTouchKeepsDesktopTargets(t *testing.T) {
	t.Run("alert buttons", func(t *testing.T) {
		view := func(open *Signal[bool], chosen *int) func() {
			return func() {
				AlertDialog(open, "Delete Notes?", "You can't undo this.",
					AlertButton{Label: "OK", OnClick: func() { *chosen++ }})
			}
		}
		open, chosen := NewSignal(true), 0
		plain := NewTester(view(open, &chosen), 400, 300)
		plain.Advance(time.Second)
		want, _ := plain.Find("OK")
		plain.Close()
		open, chosen = NewSignal(true), 0
		tt := newTesterWith(func(h *testHost) { h.fingers = true }, view(open, &chosen), 400, 300)
		tt.Advance(time.Second)
		r, _ := tt.Find("OK")
		if r != want {
			t.Errorf("with touch linked and a fine pointer the button is %v, want desktop %v", r, want)
		}
		tt.Close()
		at := Point{X: r.Center().X, Y: r.Center().Y - 23}
		open, chosen = NewSignal(true), 0
		tt = newTesterWith(func(h *testHost) { h.fingers = true }, view(open, &chosen), 400, 300)
		tt.Advance(time.Second)
		tt.ClickAt(at)
		if chosen != 0 || !open.Peek() {
			t.Errorf("with touch linked and a fine pointer, %v clicked the button: clicked %d, open %v", at, chosen, open.Peek())
		}
		tt.Close()
	})
	t.Run("segmented", func(t *testing.T) {
		view := func(selected *Signal[int]) func() {
			return func() {
				Column().Style(style.Padding(80)).Children(func() {
					Segmented(selected, "A", "B").Label("view")
				})
			}
		}
		selected := NewSignal(1)
		plain := NewTester(view(selected), 400, 300)
		plain.Advance(time.Second)
		want, _ := plain.Find("A")
		plain.Close()
		selected = NewSignal(1)
		tt := newTesterWith(func(h *testHost) { h.fingers = true }, view(selected), 400, 300)
		tt.Advance(time.Second)
		r, _ := tt.Find("A")
		if r != want {
			t.Errorf("with touch linked and a fine pointer segment A is %v, want desktop %v", r, want)
		}
		at := Point{X: r.Center().X, Y: r.Center().Y - 23}
		tt.ClickAt(at)
		if selected.Peek() != 1 {
			t.Errorf("with touch linked and a fine pointer, %v chose segment A", at)
		}
		tt.Close()
	})
}

// On a phone, a Segmented in a fixed 44-high toolbar stays inside it,
// keeping its look, and takes a tap anywhere in its 48 DIP target.
func TestSegmentedFitsToolbarOnPhone(t *testing.T) {
	view := func(selected *Signal[int]) func() {
		return func() {
			Column().Style(style.Padding(20)).Children(func() {
				Row().Label("toolbar").Style(style.Height(44), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					Segmented(selected, "A", "B").Label("view")
				})
			})
		}
	}
	selected := NewSignal(1)
	tt := NewTesterWith(view(selected), 400, 200, touchOptions)
	tt.Advance(time.Second)
	bar, ok := tt.Find("toolbar")
	if !ok {
		t.Fatal("no toolbar")
	}
	rects := map[string]Rect{}
	for _, label := range []string{"A", "B"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no segment %q", label)
		}
		rects[label] = r
		if r.Y < bar.Y || r.Y+r.H > bar.Y+bar.H {
			t.Errorf("segment %s at y %v..%v sticks out of the 44-high toolbar %v..%v", label, r.Y, r.Y+r.H, bar.Y, bar.Y+bar.H)
		}
		if r.H >= 48 {
			t.Errorf("segment %s is %v high: its look grew to make the target", label, r.H)
		}
	}
	tt.Close()
	for _, label := range []string{"A", "B"} {
		r := rects[label]
		c := r.Center()
		for _, p := range targetPoints(r) {
			offset := Point{X: p.X - c.X, Y: p.Y - c.Y}
			start, want := 1, 0
			if label == "B" {
				start, want = 0, 1
			}
			selected := NewSignal(start)
			tt := NewTesterWith(view(selected), 400, 200, touchOptions)
			tt.Advance(time.Second)
			rr, _ := tt.Find(label)
			rc := rr.Center()
			at := Point{X: rc.X + offset.X, Y: rc.Y + offset.Y}
			tt.ClickAt(at)
			if got := selected.Peek(); got != want {
				t.Errorf("segment %s: a tap on its target at %v chose %d, want %d", label, at, got, want)
			}
			tt.Close()
		}
	}
}
