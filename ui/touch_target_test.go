package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// coarseOptions is a window whose primary pointer is a finger on a touch screen.
var coarseOptions = TesterOptions{Preferences: Preferences{
	Pointer: PointerCoarse, AnyPointer: PointerCoarse, NoHover: true, NoAnyHover: true,
}}

// coarseWithMouseOptions is a phone or tablet with a mouse attached: the
// primary pointer is still coarse.
var coarseWithMouseOptions = TesterOptions{Preferences: Preferences{
	Pointer: PointerCoarse, AnyPointer: PointerFine, NoHover: true, NoAnyHover: false,
}}

// touchscreenLaptopOptions is a laptop with a mouse/trackpad and a touch
// screen: the primary pointer is fine, only AnyPointer is coarse.
var touchscreenLaptopOptions = TesterOptions{Preferences: Preferences{
	Pointer: PointerFine, AnyPointer: PointerCoarse, NoHover: false, NoAnyHover: false,
}}

// targetPoints returns 8 points 23.5 DIPs from r's center around it: a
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

// TestCoarsePointerTouchTargets checks that under a coarse primary pointer
// (Preferences.Pointer == PointerCoarse), standard controls whose visual box
// falls under 48 DIPs expand their hit area via hit slop to at least 48 DIPs
// while keeping their exact desktop visual size and layout.
func TestCoarsePointerTouchTargets(t *testing.T) {
	t.Run("AlertDialog buttons", func(t *testing.T) {
		view := func(open *Signal[bool], chosen *int) func() {
			return func() {
				AlertDialog(open, "Delete Notes?", "You can't undo this.",
					AlertButton{Label: "OK", OnClick: func() { *chosen++ }})
			}
		}
		open, chosen := NewSignal(true), 0
		desk := NewTester(view(open, &chosen), 400, 300)
		desk.Advance(time.Second)
		desktop, ok := desk.Find("OK")
		if !ok {
			t.Fatal("no OK button")
		}
		desk.Close()

		for _, tc := range []struct {
			name   string
			opts   TesterOptions
			coarse bool
		}{
			{"desktop", TesterOptions{}, false},
			{"coarse", coarseOptions, true},
			{"coarse+mouse", coarseWithMouseOptions, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				open, chosen := NewSignal(true), 0
				tt := NewTesterWith(view(open, &chosen), 400, 300, tc.opts)
				tt.Advance(time.Second)
				r, ok := tt.Find("OK")
				if !ok {
					t.Fatal("no OK button")
				}
				if r != desktop {
					t.Errorf("OK button rect = %v, want desktop %v", r, desktop)
				}
				tt.Close()

				for _, p := range targetPoints(r) {
					open, chosen := NewSignal(true), 0
					tt := NewTesterWith(view(open, &chosen), 400, 300, tc.opts)
					tt.Advance(time.Second)
					tt.ClickAt(p)
					if tc.coarse || desktop.Contains(p) {
						if chosen != 1 || open.Peek() {
							t.Errorf("tap at %v: clicked %d, open %v; want clicked", p, chosen, open.Peek())
						}
					} else if chosen != 0 || !open.Peek() {
						t.Errorf("non-coarse tap at %v clicked button: clicked %d, open %v", p, chosen, open.Peek())
					}
					tt.Close()
				}
			})
		}
	})

	t.Run("Button, TextInput, Checkbox, Radio, Switch", func(t *testing.T) {
		type probe struct {
			name string
			find string
			hit  func(tt *Tester, p Point) bool
		}
		run := func(opts TesterOptions, p probe) (Rect, []bool) {
			var btnClicks int
			var inp Element
			text := NewSignal("hi")
			chk := NewSignal(false)
			rad := NewSignal("")
			sw := NewSignal(false)
			build := func() {
				Column().Style(style.Padding(60), style.Gap(48), style.Align(style.Start)).Children(func() {
					Button("X").OnClick(func() { btnClicks++ })
					inp = TextInput(text).Label("Name").Style(style.Width(120))
					Checkbox(chk, "").Label("Check")
					Radio(rad, "a", "").Label("Choice")
					Switch(sw, "").Label("Toggle")
				})
			}
			tt := NewTesterWith(build, 400, 600, opts)
			tt.Frame()
			r, ok := tt.Find(p.find)
			if !ok {
				t.Fatalf("no %q", p.find)
			}
			tt.Close()

			pts := targetPoints(r)
			hits := make([]bool, len(pts))
			for i, pt := range pts {
				btnClicks = 0
				chk.Set(false)
				rad.Set("")
				sw.Set(false)
				tt := NewTesterWith(build, 400, 600, opts)
				tt.Frame()
				switch p.name {
				case "Button":
					tt.ClickAt(pt)
					hits[i] = btnClicks == 1
				case "TextInput":
					tt.ClickAt(pt)
					hits[i] = tt.e.focused == inp.id
				case "Checkbox":
					tt.ClickAt(pt)
					hits[i] = chk.Peek()
				case "Radio":
					tt.ClickAt(pt)
					hits[i] = rad.Peek() == "a"
				case "Switch":
					tt.ClickAt(pt)
					hits[i] = sw.Peek()
				}
				tt.Close()
			}
			return r, hits
		}

		for _, p := range []probe{
			{name: "Button", find: "X"},
			{name: "TextInput", find: "Name"},
			{name: "Checkbox", find: "Check"},
			{name: "Radio", find: "Choice"},
			{name: "Switch", find: "Toggle"},
		} {
			t.Run(p.name, func(t *testing.T) {
				deskRect, deskHits := run(TesterOptions{}, p)
				coarseRect, coarseHits := run(coarseOptions, p)
				if coarseRect != deskRect {
					t.Errorf("%s box changed under coarse pointer: %v, want %v", p.name, coarseRect, deskRect)
				}
				pts := targetPoints(deskRect)
				for i, pt := range pts {
					if !coarseHits[i] {
						t.Errorf("%s: coarse tap at %v (box %v) missed", p.name, pt, coarseRect)
					}
					wantDesk := deskRect.Contains(pt)
					if deskHits[i] != wantDesk {
						t.Errorf("%s: desktop tap at %v (box %v) hit=%v, want %v", p.name, pt, deskRect, deskHits[i], wantDesk)
					}
				}
			})
		}
	})

	t.Run("Segmented in 44-high toolbar", func(t *testing.T) {
		view := func(selected *Signal[int]) func() {
			return func() {
				Column().Style(style.Padding(40)).Children(func() {
					Row().Label("toolbar").Style(style.Height(44), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						Segmented(selected, "A", "B").Label("view")
					})
				})
			}
		}
		deskSel := NewSignal(1)
		desk := NewTester(view(deskSel), 400, 200)
		desk.Frame()
		deskA, _ := desk.Find("A")
		deskB, _ := desk.Find("B")
		desk.Close()

		sel := NewSignal(1)
		tt := NewTesterWith(view(sel), 400, 200, coarseOptions)
		tt.Frame()
		bar, _ := tt.Find("toolbar")
		rA, _ := tt.Find("A")
		rB, _ := tt.Find("B")
		if rA != deskA || rB != deskB {
			t.Fatalf("Segmented boxes changed under coarse pointer: A=%v B=%v, want %v %v", rA, rB, deskA, deskB)
		}
		if rA.Y < bar.Y || rA.Y+rA.H > bar.Y+bar.H {
			t.Errorf("segment A (%v) sticks out of 44-high toolbar (%v)", rA, bar)
		}
		// Vertically, both segments reach 48 DIPs (23.5 DIPs from center).
		// On the outer horizontal edge of A, slop reaches 23.5 DIPs left of center.
		// Clicking inside B's own box still selects B, never stolen by A's slop.
		cA := rA.Center()
		for _, pt := range []Point{
			{X: cA.X, Y: cA.Y - 23.5},
			{X: cA.X, Y: cA.Y + 23.5},
			{X: cA.X - 23.5, Y: cA.Y},
			{X: cA.X - 23.5, Y: cA.Y - 23.5},
			{X: cA.X - 23.5, Y: cA.Y + 23.5},
		} {
			sel.Set(1)
			tt.ClickAt(pt)
			if got := sel.Peek(); got != 0 {
				t.Errorf("tap at %v did not select A (got %d)", pt, got)
			}
		}
		// Tap inside B's box (even within 23.5 DIPs of A's center) selects B.
		sel.Set(0)
		tt.ClickAt(Point{X: rB.X + 2, Y: rB.Center().Y})
		if got := sel.Peek(); got != 1 {
			t.Errorf("tap inside B's own box selected %d, want 1", got)
		}
		tt.Close()
	})

	t.Run("inside ScrollView with finger tap", func(t *testing.T) {
		clicks := 0
		tt := NewTesterWith(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
					Button("X").OnClick(func() { clicks++ })
					Box().Style(style.Height(800), style.NoShrink(true))
				})
			})
		}, 300, 300, coarseOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, ok := tt.Find("X")
		if !ok {
			t.Fatal("no X button")
		}
		// 23 DIPs above center is outside the button's box and inside the 48 DIP target.
		// Over a ScrollView, touchReach (nearestPressable) is disabled, so this
		// succeeds specifically via coarse hit slop.
		at := Point{X: r.Center().X, Y: r.Center().Y - 23}
		if r.Contains(at) {
			t.Fatalf("button already %v tall", r.H)
		}
		tt.FingerDown(at)
		tt.FingerUp(at)
		tt.Frame()
		if clicks != 1 {
			t.Errorf("finger tap at %v (box %v) inside ScrollView: clicks = %d, want 1", at, r, clicks)
		}
	})
}

// TestCoarsePointerIgnoresSecondaryTouchscreen checks that a laptop with a
// fine primary pointer (mouse/trackpad) and a secondary touchscreen
// (AnyPointer == PointerCoarse), or a fine-pointer window with touch support
// linked (as in browsers), keeps exact desktop hit areas.
func TestCoarsePointerIgnoresSecondaryTouchscreen(t *testing.T) {
	t.Run("fine primary with coarse AnyPointer", func(t *testing.T) {
		clicks := 0
		tt := NewTesterWith(func() {
			Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
				Button("X").OnClick(func() { clicks++ })
			})
		}, 300, 200, touchscreenLaptopOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("X")
		outside := Point{X: r.Center().X, Y: r.Y - 4}
		tt.ClickAt(outside)
		if clicks != 0 {
			t.Errorf("tap outside button at %v with PointerFine/AnyPointerCoarse clicked (%d)", outside, clicks)
		}
	})

	t.Run("fine pointer with touch linked", func(t *testing.T) {
		clicks := 0
		tt := newTesterWith(func(h *testHost) { h.fingers = true }, func() {
			Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
				Button("X").OnClick(func() { clicks++ })
			})
		}, 300, 200)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("X")
		outside := Point{X: r.Center().X, Y: r.Y - 4}
		tt.ClickAt(outside)
		if clicks != 0 {
			t.Errorf("tap outside button at %v with fine pointer and touch linked clicked (%d)", outside, clicks)
		}
	})
}

// TestCoarsePointerComposesWithControlHeightAndHitSlop checks that coarse hit
// slop builds on Theme.ControlHeight (filling only what falls short of 48
// DIPs, adding nothing when ControlHeight >= 48), preserves larger explicit
// style.HitSlop, and responds live to SetPreferences.
func TestCoarsePointerComposesWithControlHeightAndHitSlop(t *testing.T) {
	t.Run("ControlHeight 52 adds no extra slop", func(t *testing.T) {
		clicks := 0
		tt := NewTesterWith(func() {
			th := *LightTheme()
			th.ControlHeight = 52
			Current().SetTheme(&th)
			Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
				Button("Save Changes").OnClick(func() { clicks++ })
			})
		}, 400, 200, coarseOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("Save Changes")
		if r.H != 52 {
			t.Fatalf("button height = %v, want 52", r.H)
		}
		tt.ClickAt(Point{X: r.Center().X, Y: r.Y - 2})
		if clicks != 0 {
			t.Errorf("button >= 48x48 still accepted click 2 DIPs above box")
		}
	})

	t.Run("ControlHeight 32 fills remaining 8 DIPs each side", func(t *testing.T) {
		clicks := 0
		tt := NewTesterWith(func() {
			th := *LightTheme()
			th.ControlHeight = 32
			Current().SetTheme(&th)
			Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
				Button("Save Changes").OnClick(func() { clicks++ })
			})
		}, 400, 200, coarseOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("Save Changes")
		if r.H != 32 {
			t.Fatalf("button height = %v, want 32", r.H)
		}
		tt.ClickAt(Point{X: r.Center().X, Y: r.Y - 7.5})
		if clicks != 1 {
			t.Errorf("7.5 DIPs above 32-high button missed (clicks=%d)", clicks)
		}
		tt.ClickAt(Point{X: r.Center().X, Y: r.Y - 9})
		if clicks != 1 {
			t.Errorf("9 DIPs above 32-high button hit (clicks=%d, want 1)", clicks)
		}
	})

	t.Run("larger explicit HitSlop is preserved", func(t *testing.T) {
		clicks := 0
		tt := NewTesterWith(func() {
			Column().Style(style.Padding(80), style.Align(style.Start)).Children(func() {
				Box().Label("btn").Style(style.Width(20), style.Height(20), style.HitSlop(30)).
					OnClick(func() { clicks++ })
			})
		}, 300, 300, coarseOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("btn")
		tt.ClickAt(Point{X: r.Center().X, Y: r.Y - 25})
		if clicks != 1 {
			t.Errorf("explicit HitSlop(30) shrank under coarse pointer: clicks=%d", clicks)
		}
	})

	t.Run("live SetPreferences toggle", func(t *testing.T) {
		clicks := 0
		tt := NewTester(func() {
			Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
				Button("X").OnClick(func() { clicks++ })
			})
		}, 300, 200)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("X")
		above := Point{X: r.Center().X, Y: r.Center().Y - 23}
		tt.ClickAt(above)
		if clicks != 0 {
			t.Fatalf("fine pointer clicked outside box")
		}
		tt.SetPreferences(coarseOptions.Preferences)
		tt.ClickAt(above)
		if clicks != 1 {
			t.Fatalf("after switching to PointerCoarse, tap at %v missed", above)
		}
		tt.SetPreferences(Preferences{Pointer: PointerFine})
		tt.ClickAt(above)
		if clicks != 1 {
			t.Fatalf("after switching back to PointerFine, tap at %v still hit", above)
		}
	})
}

// TestCoarsePointerExcludesNonControlsAndDoesNotStackTouchReach checks that
// selectable plain text and disabled controls do not get coarse slop, and that
// touchReach (nearestPressable) does not stack on top of the 48 DIP target.
func TestCoarsePointerExcludesNonControlsAndDoesNotStackTouchReach(t *testing.T) {
	t.Run("selectable text is not expanded", func(t *testing.T) {
		tt := NewTesterWith(func() {
			Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
				Text("Hi").Selectable()
			})
		}, 300, 200, coarseOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("Hi")
		// 10 DIPs above a plain selectable Text should not hit or focus it.
		tt.ClickAt(Point{X: r.Center().X, Y: r.Y - 10})
		if tt.e.focused != 0 {
			t.Errorf("tap 10 DIPs above selectable text focused node %d", tt.e.focused)
		}
	})

	t.Run("disabled control does not steal neighbor tap", func(t *testing.T) {
		clicks := 0
		tt := NewTesterWith(func() {
			Row().Style(style.Padding(60), style.Gap(12), style.Align(style.Center)).Children(func() {
				Box().Label("off").Style(style.Width(16), style.Height(16)).Disabled(true).OnClick(func() {})
				Box().Label("on").Style(style.Width(16), style.Height(16)).OnClick(func() { clicks++ })
			})
		}, 300, 200, coarseOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		off, _ := tt.Find("off")
		on, _ := tt.Find("on")
		// 2 DIPs to the right of "off" is closer to "off" than "on", but "off"
		// is disabled so "on"'s coarse slop should take the tap.
		at := Point{X: off.X + off.W + 2, Y: on.Center().Y}
		tt.ClickAt(at)
		if clicks != 1 {
			t.Errorf("disabled sibling stole tap at %v: clicks=%d, want 1", at, clicks)
		}
	})

	t.Run("touchReach does not stack past 48 DIP target", func(t *testing.T) {
		chk := NewSignal(false)
		tt := NewTesterWith(func() {
			Column().Style(style.Padding(80), style.Align(style.Start)).Children(func() {
				Checkbox(chk, "").Label("Check")
			})
		}, 300, 300, coarseOptions)
		t.Cleanup(tt.Close)
		tt.Frame()
		r, _ := tt.Find("Check")
		// 28 DIPs above center is 20 DIPs above the 16x16 box: past both the
		// 48x48 target (24 DIPs from center) and touchReach (14 DIPs from edge).
		far := Point{X: r.Center().X, Y: r.Center().Y - 28}
		tt.FingerDown(far)
		tt.FingerUp(far)
		tt.Frame()
		if chk.Peek() {
			t.Errorf("finger tap 28 DIPs from center (20 DIPs from edge) toggled 16x16 checkbox; touchReach stacked on coarse slop")
		}
	})
}
