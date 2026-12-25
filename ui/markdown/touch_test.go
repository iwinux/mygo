package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A finger dragging over a reply pans the ScrollView it is in rather
// than selecting its text, whether the view keeps its own selection or
// shares one around it (#3450).
func TestFingerPansOverView(t *testing.T) {
	md := strings.Repeat("A paragraph to drag a finger over.\n\n", 200)
	for _, share := range []bool{false, true} {
		st := ui.NewScrollState()
		tt := ui.NewTester(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(st).Children(func() {
				View(md, &Options{ShareSelection: share})
			})
		}, 390, 760)
		tt.Frame()
		tt.FingerDown(ui.Point{X: 200, Y: 500})
		for i := 1; i <= 20; i++ {
			tt.FingerMove(ui.Point{X: 200, Y: 500 - float32(i)*15})
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerUp(ui.Point{X: 200, Y: 200})
		tt.Advance(16 * time.Millisecond)
		if y := st.Y(); y < 250 {
			t.Errorf("ShareSelection %v: scrolled %v", share, y)
		}
		tt.Close()
	}
}

func selectedPlain(view *ViewElement) string {
	parts := view.SelectedTexts()
	if len(parts) == 0 {
		return ""
	}
	var out strings.Builder
	for i, p := range parts {
		if i > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString(string([]rune(p.Text)[p.Start:p.End]))
	}
	return out.String()
}

func touchReadView(t *testing.T, md string) (*ui.Tester, *ViewElement, *ui.ScrollState) {
	t.Helper()
	st := ui.NewScrollState()
	var view *ViewElement
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(st).Children(func() {
			view = View(md, nil)
		})
	}, 390, 760)
	tt.Frame()
	t.Cleanup(tt.Close)
	return tt, view, st
}

func paraPoint(t *testing.T, tt *ui.Tester, text string, frac float32) ui.Point {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("could not find paragraph %q", text)
	}
	return ui.Point{X: r.X + r.W*frac, Y: r.Y + r.H/2}
}

const touchSelectDoc = "Alpha beta gamma delta.\n\nEpsilon zeta eta theta.\n\nIota kappa lambda mu.\n\nNu xi omicron pi."

func TestTouchLongPressThenDragExtends(t *testing.T) {
	tt, view, st := touchReadView(t, touchSelectDoc+"\n\n"+strings.Repeat("Trailing filler paragraph for scrolling.\n\n", 40))
	p1 := paraPoint(t, tt, "Alpha beta gamma delta.", 0.25)
	p2 := paraPoint(t, tt, "Epsilon zeta eta theta.", 0.6)

	tt.FingerDown(p1)
	tt.Advance(600 * time.Millisecond)
	word := selectedPlain(view)
	if word == "" {
		t.Fatal("long press selected nothing")
	}

	// Dragging without lifting extends word by word without panning.
	tt.FingerMove(ui.Point{X: (p1.X + p2.X) / 2, Y: (p1.Y + p2.Y) / 2})
	tt.FingerMove(p2)
	extended := selectedPlain(view)
	if extended == word || !strings.Contains(extended, "\n") {
		t.Fatalf("dragging after long press left selection %q (was %q)", extended, word)
	}
	if y := st.Y(); y != 0 {
		t.Errorf("dragging after long press scrolled the view to %v", y)
	}
}

func TestTouchLongPressDragLiftKeepsSelection(t *testing.T) {
	tt, view, _ := touchReadView(t, touchSelectDoc)
	p1 := paraPoint(t, tt, "Alpha beta gamma delta.", 0.25)
	p2 := paraPoint(t, tt, "Epsilon zeta eta theta.", 0.6)

	tt.FingerDown(p1)
	tt.Advance(600 * time.Millisecond)
	tt.FingerMove(p2)
	want := selectedPlain(view)
	if want == "" || !strings.Contains(want, "\n") {
		t.Fatalf("drag selection before lift = %q, want multi-paragraph range", want)
	}
	tt.FingerUp(p2)
	tt.Frame()
	if got := selectedPlain(view); got != want {
		t.Fatalf("after lift, selection = %q, want %q", got, want)
	}
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("after lift, edit menu = %q, want copy", menu)
	}
	if !tt.Command("copy") || tt.Clipboard() != want {
		t.Errorf("copy after lift = %q, want %q", tt.Clipboard(), want)
	}
}

func TestTouchSecondFingerChangesNothing(t *testing.T) {
	t.Run("during selection", func(t *testing.T) {
		tt, view, _ := touchReadView(t, touchSelectDoc)
		p1 := paraPoint(t, tt, "Alpha beta gamma delta.", 0.25)
		p2 := paraPoint(t, tt, "Epsilon zeta eta theta.", 0.5)
		p3 := paraPoint(t, tt, "Iota kappa lambda mu.", 0.2)
		p4 := paraPoint(t, tt, "Nu xi omicron pi.", 0.8)

		tt.FingerDown(p1)
		tt.Advance(600 * time.Millisecond)
		tt.FingerMove(p2)
		want := selectedPlain(view)
		if want == "" || !strings.Contains(want, "\n") {
			t.Fatalf("initial drag selection = %q, want multi-paragraph range", want)
		}

		// A second finger lands and moves over other paragraphs while the first
		// is still selecting.
		tt.Finger(1, ui.TouchBegan, p3)
		tt.Finger(1, ui.TouchMoved, p4)
		tt.Finger(1, ui.TouchEnded, p4)
		if got := selectedPlain(view); got != want {
			t.Fatalf("second finger during selection changed it to %q, want %q", got, want)
		}

		tt.FingerUp(p2)
		tt.Frame()
		if got := selectedPlain(view); got != want {
			t.Fatalf("after first finger lifts, selection = %q, want %q", got, want)
		}
	})

	t.Run("after selection", func(t *testing.T) {
		tt, view, _ := touchReadView(t, touchSelectDoc)
		p1 := paraPoint(t, tt, "Alpha beta gamma delta.", 0.25)
		p2 := paraPoint(t, tt, "Epsilon zeta eta theta.", 0.5)
		p3 := paraPoint(t, tt, "Iota kappa lambda mu.", 0.2)
		p4 := paraPoint(t, tt, "Nu xi omicron pi.", 0.8)

		tt.FingerDown(p1)
		tt.Advance(600 * time.Millisecond)
		tt.FingerMove(p2)
		tt.FingerUp(p2)
		tt.Frame()
		want := selectedPlain(view)
		if want == "" || !strings.Contains(want, "\n") {
			t.Fatalf("selection after lift = %q, want multi-paragraph range", want)
		}

		// Two fingers land and pinch (first finger down, second cancels it and
		// zooms), as mobile/surface.go translates multi-touch.
		tt.FingerDown(p4)
		tt.FingerCancel()
		tt.Pinch(p3, 1.5)
		if got := selectedPlain(view); got != want {
			t.Fatalf("two-finger gesture after selection changed it to %q, want %q", got, want)
		}
		if !tt.Command("copy") || tt.Clipboard() != want {
			t.Errorf("copy after two-finger gesture = %q, want %q", tt.Clipboard(), want)
		}
	})
}

func TestTouchCancelRestoresSelection(t *testing.T) {
	t.Run("long press move cancel with no prior selection", func(t *testing.T) {
		tt, view, _ := touchReadView(t, touchSelectDoc)
		p1 := paraPoint(t, tt, "Alpha beta gamma delta.", 0.25)
		p2 := paraPoint(t, tt, "Epsilon zeta eta theta.", 0.6)

		tt.FingerDown(p1)
		tt.Advance(600 * time.Millisecond)
		tt.FingerMove(p2)
		if selectedPlain(view) == "" {
			t.Fatal("expected selection before cancel")
		}
		tt.FingerCancel()
		if got := selectedPlain(view); got != "" {
			t.Fatalf("after cancel, selection = %q, want empty", got)
		}
	})

	t.Run("long press move cancel restores prior selection", func(t *testing.T) {
		tt, view, _ := touchReadView(t, touchSelectDoc)
		p1 := paraPoint(t, tt, "Alpha beta gamma delta.", 0.25)
		p2 := paraPoint(t, tt, "Epsilon zeta eta theta.", 0.5)
		p3 := paraPoint(t, tt, "Iota kappa lambda mu.", 0.25)
		p4 := paraPoint(t, tt, "Nu xi omicron pi.", 0.6)

		// Establish an initial selection.
		tt.FingerDown(p1)
		tt.Advance(600 * time.Millisecond)
		tt.FingerMove(p2)
		tt.FingerUp(p2)
		tt.Frame()
		want := selectedPlain(view)
		if want == "" || !strings.Contains(want, "\n") {
			t.Fatalf("prior selection = %q, want multi-paragraph range", want)
		}

		// A new finger long-presses, extends, and is then cancelled.
		tt.FingerDown(p3)
		tt.Advance(600 * time.Millisecond)
		tt.FingerMove(p4)
		tt.FingerCancel()
		if got := selectedPlain(view); got != want {
			t.Fatalf("after cancel, selection = %q, want restored %q", got, want)
		}
		if !tt.Command("copy") || tt.Clipboard() != want {
			t.Errorf("copy after cancel = %q, want %q", tt.Clipboard(), want)
		}
	})

	t.Run("bottom press cancelled before long press selects nothing", func(t *testing.T) {
		// Short document (does not overflow ScrollView, so press fires immediately)
		// and tall document (press fires after pressDelay), then cancelled like
		// Android's bottom-edge gesture nav ACTION_CANCEL.
		for _, tc := range []struct {
			name  string
			extra string
			wait  time.Duration
		}{
			{"short view", "", 0},
			{"scrollable view after press delay", "\n\n" + strings.Repeat("Filler paragraph.\n\n", 40), 150 * time.Millisecond},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tt, view, _ := touchReadView(t, touchSelectDoc+tc.extra)
				bottom := paraPoint(t, tt, "Nu xi omicron pi.", 0.5)
				tt.FingerDown(bottom)
				if tc.wait > 0 {
					tt.Advance(tc.wait)
				}
				tt.FingerCancel()
				if got := selectedPlain(view); got != "" {
					t.Fatalf("cancelled bottom press selected %q, want empty", got)
				}
			})
		}
	})
}

func TestTouchQuickSwipeScrollsAndSelectsNothing(t *testing.T) {
	md := touchSelectDoc + "\n\n" + strings.Repeat("A paragraph to swipe across cleanly.\n\n", 80)
	for _, tc := range []struct {
		name string
		wait time.Duration
	}{
		{"immediate", 0},
		{"after press delay", 150 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt, view, st := touchReadView(t, md)
			tt.FingerDown(ui.Point{X: 200, Y: 500})
			if tc.wait > 0 {
				tt.Advance(tc.wait)
				// Small horizontal jitter within slop before crossing into a pan.
				tt.FingerMove(ui.Point{X: 204, Y: 498})
			}
			for i := 1; i <= 20; i++ {
				tt.FingerMove(ui.Point{X: 200, Y: 500 - float32(i)*15})
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(ui.Point{X: 200, Y: 200})
			tt.Advance(16 * time.Millisecond)
			if y := st.Y(); y < 200 {
				t.Errorf("swipe scrolled only %v", y)
			}
			if got := selectedPlain(view); got != "" {
				t.Errorf("swipe selected %q, want empty", got)
			}
		})
	}
}
