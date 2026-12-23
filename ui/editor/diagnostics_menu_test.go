package editor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCodeEditorNoScrollbarDiagnostics(t *testing.T) {
	ct := newEditorTest(t, "", "|"+strings.Repeat("line\n", 200))
	ct.tt.SetScale(1)
	ct.st.Scrollbar = ScrollbarStyle{TrackWidth: 14, ThumbWidth: 10}
	ct.st.SetDiagnostics(ct.st.Buffer.Version(), []Diagnostic{{Start: ct.st.Buffer.Offset(Pos{Line: 150}), End: ct.st.Buffer.Offset(Pos{Line: 150}) + 4, Severity: SeverityError}})
	ct.st.KeepScrollbars = true
	ct.tt.Move(-10, -10)
	ct.tt.Frame()

	span := float32(ct.st.ed.scrollMax()) + ct.st.ed.viewH
	diagY := int(float32(ct.st.ed.view.heights.top(150))/span*400) + 1
	pixel := func(x, y int) style.Color {
		c := ct.tt.Image().RGBAAt(x, y)
		return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	}
	if got, want := pixel(599, diagY), ct.st.ed.theme.Error; got != want {
		t.Fatalf("diagnostic mark pixel before NoScrollbarDiagnostics = %v, want %v", got, want)
	}

	ct.st.NoScrollbarDiagnostics = true
	ct.tt.Frame()
	if got := pixel(599, diagY); got == ct.st.ed.theme.Error {
		t.Fatalf("NoScrollbarDiagnostics left diagnostic mark on scrollbar: %v", got)
	}
}

func TestCodeEditorMessagelessDiagnosticShowsNoHover(t *testing.T) {
	st := &State{Buffer: NewBuffer("teh world\n")}
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 600, 300)
	tt.Frame()
	st.SetDiagnostics(st.Buffer.Version(), []Diagnostic{{Start: 0, End: 3, Severity: SeverityError}})
	tt.Frame()

	ed := &st.ed
	tt.Move(ed.textX+ed.view.charWidth, float32(-ed.scrollY)+ed.view.lineHeight/2)
	tt.Advance(time.Hour)
	tt.Frame()
	if ed.hover.shown {
		t.Fatal("pointer rest opened a hover card for a message-less diagnostic")
	}

	st.Run(ShowHover)
	tt.Frame()
	if ed.hover.shown {
		t.Fatal("ShowHover opened a hover card for a message-less diagnostic")
	}

	// A diagnostic with a message still opens its hover card.
	st.SetDiagnostics(st.Buffer.Version(), []Diagnostic{{Start: 0, End: 3, Severity: SeverityError, Message: "typo"}})
	tt.Frame()
	st.Run(ShowHover)
	tt.Frame()
	if !ed.hover.shown || !tt.HasText("typo") {
		t.Fatalf("diagnostic with message did not open hover: shown=%v hasText=%v", ed.hover.shown, tt.HasText("typo"))
	}
}

func TestCodeEditorContextMenuBefore(t *testing.T) {
	var gotOffset int
	var chosen string
	st := &State{
		Buffer: NewBuffer("teh world"),
		ContextMenuBefore: func(m *ui.Menu, offset int) {
			gotOffset = offset
			if offset >= 0 && offset <= 3 {
				m.Item("the").OnClick(func() { chosen = "the" })
				m.Separator()
				m.Item("Ignore Spelling").OnClick(func() { chosen = "ignore" })
			}
		},
	}
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 600, 300)
	tt.Frame()

	r, ok := st.Rect(1)
	if !ok {
		t.Fatal("Rect(1) not visible")
	}
	tt.RightClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	if gotOffset < 0 || gotOffset > 3 {
		t.Fatalf("right-click on 'teh' passed offset %d, want in [0,3]", gotOffset)
	}
	menu := tt.Menu()
	wantPrefix := []string{"the", "-", "Ignore Spelling", "-", "Cut", "Copy", "Paste"}
	if len(menu) < len(wantPrefix) || !slices.Equal(menu[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("menu = %q, want prefix %q", menu, wantPrefix)
	}
	if err := tt.ChooseMenuItem("the"); err != nil {
		t.Fatal(err)
	}
	if chosen != "the" {
		t.Fatalf("chosen = %q, want 'the'", chosen)
	}

	// Right-clicking a non-flagged word adds nothing and emits no leading separator.
	rWorld, ok := st.Rect(6)
	if !ok {
		t.Fatal("Rect(6) not visible")
	}
	tt.RightClickAt(ui.Point{X: rWorld.X + 2, Y: rWorld.Y + rWorld.H/2})
	if gotOffset < 4 || gotOffset > 9 {
		t.Fatalf("right-click on 'world' passed offset %d, want in [4,9]", gotOffset)
	}
	menu = tt.Menu()
	if len(menu) == 0 || menu[0] != "Cut" {
		t.Fatalf("menu on non-flagged word = %q, want 'Cut' first without leading separator", menu)
	}
	tt.CloseMenu()

	// Right-clicking past the end of the line passes -1.
	tt.RightClickAt(ui.Point{X: 500, Y: rWorld.Y + rWorld.H/2})
	if gotOffset != -1 {
		t.Fatalf("right-click off text passed offset %d, want -1", gotOffset)
	}
	menu = tt.Menu()
	if len(menu) == 0 || menu[0] != "Cut" {
		t.Fatalf("menu off text = %q, want 'Cut' first", menu)
	}
	tt.CloseMenu()

	// Keyboard-opened context menu uses the caret offset even if the pointer rests elsewhere.
	st.Select(1, 1)
	tt.Move(rWorld.X+2, rWorld.Y+rWorld.H/2)
	tt.Key(ui.Shift, ui.KeyF10)
	tt.Frame()
	if gotOffset != 1 {
		t.Fatalf("keyboard context menu passed offset %d, want caret 1", gotOffset)
	}
	menu = tt.Menu()
	if len(menu) < len(wantPrefix) || !slices.Equal(menu[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("keyboard menu = %q, want prefix %q", menu, wantPrefix)
	}
}

func TestCodeEditorContextMenuBeforeInOffsetContainer(t *testing.T) {
	var gotOffset int
	st := &State{
		Buffer: NewBuffer("teh world"),
		ContextMenuBefore: func(m *ui.Menu, offset int) {
			gotOffset = offset
			if offset >= 0 && offset <= 3 {
				m.Item("the")
			}
		},
	}
	var edEl ui.Element
	tt := newTester(func() {
		ui.Box().Style(style.Padding(40, 80), fillStyle).Children(func() {
			edEl = focus(View(st).Style(fillStyle))
		})
	}, 600, 300)
	tt.Frame()

	r, ok := st.Rect(1)
	if !ok {
		t.Fatal("Rect(1) not visible")
	}
	wx, wy := edEl.LocalToWindow(r.X+2, r.Y+r.H/2)
	tt.RightClickAt(ui.Point{X: wx, Y: wy})
	if gotOffset < 0 || gotOffset > 3 {
		t.Fatalf("right-click in offset container passed offset %d, want in [0,3]", gotOffset)
	}
	if menu := tt.Menu(); len(menu) == 0 || menu[0] != "the" {
		t.Fatalf("menu in offset container = %q, want 'the' first", menu)
	}
}
