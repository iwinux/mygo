//go:build !mygo_noinspector

package ui

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// showLayout shows the layout of the element keyed k, and returns it.
func showLayout(t *testing.T, tt *Tester, in *inspector, k string) nodeID {
	t.Helper()
	id := keyedNode(tt, k)
	if id == 0 {
		t.Fatalf("no element is keyed %q", k)
	}
	handle(func() { in.toggleLayout(id) })
	tt.Frame()
	tt.Frame()
	return id
}

// roomOf returns the room the overlay hatches in id, from id's origin.
func roomOf(tt *Tester, in *inspector, id nodeID) []Rect {
	r := tt.e.absRect(id)
	var out []Rect
	for _, g := range in.layoutRoom(id) {
		out = append(out, Rect{g.X - r.X, g.Y - r.Y, g.W, g.H})
	}
	return out
}

// tracksOf returns where the tracks of grid id went, from its origin.
func tracksOf(t *testing.T, in *inspector, id nodeID) *inspTracks {
	t.Helper()
	tr := in.tracks[id]
	if tr == nil {
		t.Fatal("the grid told no tracks")
	}
	return tr
}

func gridView(extra style.Attr) func() {
	return func() {
		Box().Key("grid").Style(style.Width(340), style.Height(220), style.Columns(style.Tracks(style.Fixed(100), style.Fixed(100))),
			style.Rows(style.Tracks(style.Fixed(50), style.Fixed(50))), style.GapX(20), style.GapY(10), extra).Children(func() {
			for range 4 {
				Box().Style(style.Width(10), style.Height(10), style.Background(style.RGB(0, 128, 0)))
			}
		})
	}
}

func TestInspectorShowsGridTracks(t *testing.T) {
	tt, in := inspected(gridView(style.Attr{}))
	openInspector(tt, in)
	id := showLayout(t, tt, in, "grid")
	tr := tracksOf(t, in, id)
	if !slices.Equal(tr.cols, [][2]float32{{0, 100}, {120, 100}}) || !slices.Equal(tr.rows, [][2]float32{{0, 50}, {60, 50}}) {
		t.Errorf("tracks: %v, %v", tr.cols, tr.rows)
	}
	// The gaps, as tall and as wide as the grid.
	if got, want := roomOf(tt, in, id), []Rect{{100, 0, 20, 220}, {0, 50, 340, 10}}; !slices.Equal(got, want) {
		t.Errorf("gaps: %v, want %v", got, want)
	}
	// They show over what was the white between cells.
	if c := tt.Image().RGBAAt(110, 200); c == (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the gap isn't painted: %v", c)
	}
}

// Tracks move as the grid places them, not only as they are sized.
func TestInspectorGridTracksArePlaced(t *testing.T) {
	tt, in := inspected(gridView(style.Of(style.Justify(style.Center), style.AlignContent(style.End))))
	openInspector(tt, in)
	id := showLayout(t, tt, in, "grid")
	tr := tracksOf(t, in, id)
	if !slices.Equal(tr.cols, [][2]float32{{60, 100}, {180, 100}}) || !slices.Equal(tr.rows, [][2]float32{{110, 50}, {170, 50}}) {
		t.Errorf("tracks: %v, %v", tr.cols, tr.rows)
	}
	// Where the layout put the cells' children says the same.
	var at [][2]float32
	g := tt.e.absRect(id)
	for c := tt.e.firstKid(id); c != 0; c = tt.e.nextKid(c, id) {
		r := tt.e.absRect(c)
		at = append(at, [2]float32{r.X - g.X, r.Y - g.Y})
	}
	if want := [][2]float32{{60, 110}, {180, 110}, {60, 170}, {180, 170}}; !slices.Equal(at, want) {
		t.Errorf("the children are at %v, want %v", at, want)
	}
}

// A layout done before the badge is clicked still gives its tracks, and
// the grid's children stay where they were.
func TestInspectorGridTracksOfACachedLayout(t *testing.T) {
	var child Element
	tt, in := inspected(func() {
		Box().Key("grid").Style(style.Width(300), style.Height(100), style.Columns(style.Tracks(style.Fixed(100), style.Fixed(100))),
			style.Align(style.Baseline)).Children(func() {
			child = Text("One")
			Text("Two").Style(style.FontSize(24))
		})
	})
	openInspector(tt, in)
	tt.Frame()
	before := child.Bounds()
	id := showLayout(t, tt, in, "grid")
	if tr := tracksOf(t, in, id); !slices.Equal(tr.cols, [][2]float32{{0, 100}, {100, 100}}) {
		t.Errorf("columns: %v", tr.cols)
	}
	if after := child.Bounds(); after != before {
		t.Errorf("the child moved from %v to %v", before, after)
	}
}

func TestInspectorGridTracksRightToLeft(t *testing.T) {
	tt, in := inspected(func() {
		Box().Direction(RightToLeft).Children(func() { gridView(style.Attr{})() })
	})
	openInspector(tt, in)
	id := showLayout(t, tt, in, "grid")
	// From the left, as they paint: the first column is the rightmost.
	tr := tracksOf(t, in, id)
	if !slices.Equal(tr.cols, [][2]float32{{120, 100}, {240, 100}}) {
		t.Errorf("columns: %v", tr.cols)
	}
	if got, want := roomOf(tt, in, id), []Rect{{220, 0, 20, 220}, {0, 50, 340, 10}}; !slices.Equal(got, want) {
		t.Errorf("gaps: %v, want %v", got, want)
	}
}

func TestInspectorFlexRoom(t *testing.T) {
	tt, in := inspected(func() {
		Row().Key("row").Style(style.Width(300), style.Height(40), style.Gap(10)).Children(func() {
			Box().Style(style.Width(50), style.Height(40))
			Box().Style(style.Width(50), style.Height(40))
		})
	})
	openInspector(tt, in)
	id := showLayout(t, tt, in, "row")
	// The gap, then the free space after the children.
	if got, want := roomOf(tt, in, id), []Rect{{50, 0, 10, 40}, {110, 0, 190, 40}}; !slices.Equal(got, want) {
		t.Errorf("room: %v, want %v", got, want)
	}
	// Right to left, the children start at the right.
	tt.e.setDirection(true)
	tt.Frame()
	tt.Frame()
	if got, want := roomOf(tt, in, id), []Rect{{0, 0, 190, 40}, {240, 0, 10, 40}}; !slices.Equal(got, want) {
		t.Errorf("room right to left: %v, want %v", got, want)
	}
}

func TestInspectorFlexRoomOfAColumn(t *testing.T) {
	tt, in := inspected(func() {
		Column().Key("col").Style(style.Width(100), style.Height(100), style.Justify(style.End)).Children(func() {
			Box().Style(style.Width(100), style.Height(20))
			Box().Style(style.Width(100), style.Height(20))
		})
	})
	openInspector(tt, in)
	id := showLayout(t, tt, in, "col")
	if got, want := roomOf(tt, in, id), []Rect{{0, 0, 100, 60}}; !slices.Equal(got, want) {
		t.Errorf("room: %v, want %v", got, want)
	}
}

func TestInspectorFlexRoomOfWrappedLines(t *testing.T) {
	tt, in := inspected(func() {
		Row().Key("row").Style(style.Width(100), style.Height(100), style.Wrap(true), style.GapX(10), style.GapY(5), style.AlignContent(style.Start)).Children(func() {
			Box().Style(style.Width(60), style.Height(20))
			Box().Style(style.Width(60), style.Height(20))
		})
	})
	openInspector(tt, in)
	id := showLayout(t, tt, in, "row")
	want := []Rect{
		{60, 0, 40, 20},  // beside the first line's child
		{0, 20, 100, 5},  // between the lines
		{60, 25, 40, 20}, // beside the second's
		{0, 45, 100, 55}, // below them
	}
	if got := roomOf(tt, in, id); !slices.Equal(got, want) {
		t.Errorf("room: %v, want %v", got, want)
	}
}

// What scrolls out of a container isn't shown outside it.
func TestInspectorFlexRoomWhileScrolled(t *testing.T) {
	tt, in := inspected(func() {
		Column().Key("list").Style(style.Width(100), style.Height(100), style.Overflow(style.Scroll), style.Gap(10)).Children(func() {
			Box().Style(style.Width(100), style.Height(80), style.NoShrink(true))
			Box().Style(style.Width(100), style.Height(80), style.NoShrink(true))
		})
	})
	openInspector(tt, in)
	id := showLayout(t, tt, in, "list")
	tt.Scroll(Point{50, 50}, 0, 40)
	tt.Frame()
	tt.Frame()
	if got, want := roomOf(tt, in, id), []Rect{{0, 40, 100, 10}}; !slices.Equal(got, want) {
		t.Errorf("room: %v, want %v", got, want)
	}
}

func TestInspectorLayoutBadges(t *testing.T) {
	tt, in := inspected(func() {
		Box().Key("grid").Style(style.Width(100), style.Height(100), style.Columns(style.Repeat(2, style.Fr(1)))).Children(func() {
			Box().Style(style.Width(10), style.Height(10))
		})
		Row().Key("row").Children(func() {
			Box().Style(style.Width(10), style.Height(10))
			Box().Style(style.Width(10), style.Height(10))
		})
		// One child says nothing of its layout.
		Row().Key("single").Children(func() { Box().Style(style.Width(10), style.Height(10)) })
	})
	openInspector(tt, in)
	kinds := map[any]string{}
	for _, r := range in.rows.Peek() {
		if k := tt.e.nodeKey(r.key.id); k != nil && !r.key.close {
			switch {
			case r.badge && r.grid:
				kinds[k] = "grid"
			case r.badge:
				kinds[k] = "flex"
			default:
				kinds[k] = ""
			}
		}
	}
	if kinds["grid"] != "grid" || kinds["row"] != "flex" || kinds["single"] != "" {
		t.Errorf("kinds: %v", kinds)
	}
	if !tt.HasText("grid") || !tt.HasText("flex") {
		t.Fatalf("no badges: %q", shownTexts(tt))
	}
	if err := tt.Click("Show the layout of Column"); err != nil {
		t.Fatal(err)
	}
	if !in.layoutOn[keyedNode(tt, "grid")] || len(in.layoutOn) != 1 {
		t.Fatalf("clicking the badge shows %v", in.layoutOn)
	}
	if err := tt.Click("Show the layout of Column"); err != nil {
		t.Fatal(err)
	}
	if len(in.layoutOn) != 0 {
		t.Errorf("clicking it again leaves %v", in.layoutOn)
	}
}

func TestInspectorClosingDropsLayouts(t *testing.T) {
	tt, in := inspected(gridView(style.Attr{}))
	openInspector(tt, in)
	showLayout(t, tt, in, "grid")
	tt.Click("Close")
	if in.layoutOn != nil || in.tracks != nil {
		t.Errorf("after closing: %v, %v", in.layoutOn, in.tracks)
	}
	openInspector(tt, in)
	if len(in.layoutOn) != 0 {
		t.Errorf("opened again, layouts show: %v", in.layoutOn)
	}
}

func TestInspectorDrawsTextBaselinesAndXHeights(t *testing.T) {
	var boxEl, textEl Element
	tt, in := inspected(func() {
		Column().Style(style.Padding(20), style.Gap(10)).Children(func() {
			boxEl = Box().Key("box").Style(style.Width(80), style.Height(30))
			textEl = Text("First line\nSecond line").Key("txt").Style(
				style.FontSize(18),
				style.Padding(6, 10, 4, 12),
			)
		})
	})
	openInspector(tt, in)

	l := tt.e.tcache[textEl.id].l
	if l == nil || len(l.Lines) != 2 {
		t.Fatalf("expected 2 laid-out lines, got layout=%v", l)
	}
	r := tt.e.absRect(textEl.id)
	left, top, _, _ := tt.e.style(textEl.id).edges()
	ox, oy := r.X+left, r.Y+top
	_, xh := tt.e.text.Heights(l.Params.Style)
	if xh <= 0 {
		t.Fatalf("expected positive x-height, got %v", xh)
	}

	collectLines := func(c style.Color) []scene.Rect {
		want := sceneColor(c)
		var out []scene.Rect
		for _, op := range tt.h.last.Ops {
			if op.Kind == scene.OpFill && op.Color == want {
				out = append(out, op.Rect)
			}
		}
		return out
	}

	assertNear := func(name string, got, want float32) {
		t.Helper()
		if d := math.Abs(float64(got - want)); d > 0.5 {
			t.Errorf("%s = %v, want %v (diff %v > 0.5 DIP)", name, got, want, d)
		}
	}

	checkOverlay := func(label string) {
		t.Helper()
		baseOps := collectLines(inspBaseline)
		xhOps := collectLines(inspXHeight)
		if len(baseOps) != 2 || len(xhOps) != 2 {
			t.Fatalf("%s: got %d baseline ops and %d x-height ops, want 2 each", label, len(baseOps), len(xhOps))
		}
		for i, ln := range l.Lines {
			wantX0 := ox + ln.X
			wantX1 := ox + ln.X + ln.Width
			wantBase := oy + ln.Baseline
			wantXH := oy + ln.Baseline - xh

			b := baseOps[i]
			assertNear(label+" baseline x0", b.X, wantX0)
			assertNear(label+" baseline x1", b.X+b.W, wantX1)
			assertNear(label+" baseline y", b.Y+b.H/2, wantBase)

			x := xhOps[i]
			assertNear(label+" x-height x0", x.X, wantX0)
			assertNear(label+" x-height x1", x.X+x.W, wantX1)
			assertNear(label+" x-height y", x.Y+x.H/2, wantXH)
		}
	}

	// Highlighting via hover draws both lines' baselines and x-heights without shaping anew.
	shapedBefore := tt.e.stats.Shaped
	handle(func() { in.hover(textEl.id) })
	tt.Frame()
	if tt.e.stats.Shaped != shapedBefore {
		t.Errorf("highlighting reshaped text: before=%d after=%d", shapedBefore, tt.e.stats.Shaped)
	}
	checkOverlay("hover")

	// Choosing/picking the text element (as on a phone without hover) keeps them drawn.
	handle(func() {
		in.hover(0)
		in.choose(textEl.id)
	})
	tt.Frame()
	checkOverlay("selected")

	// Highlighting a non-text box draws no text lines.
	handle(func() {
		in.choose(boxEl.id)
		in.hover(boxEl.id)
	})
	tt.Frame()
	if len(collectLines(inspBaseline)) != 0 || len(collectLines(inspXHeight)) != 0 {
		t.Errorf("non-text box drew text lines: base=%d xh=%d", len(collectLines(inspBaseline)), len(collectLines(inspXHeight)))
	}
}
