package markdown

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// TestTaskCheckBoxCenteredOnLowercase checks that a task item's check box is
// vertically centred on its first line's lowercase letters (baseline minus half
// the x-height) across block structures, font sizes, line heights and theme
// changes, and that clicks and the focus ring still cover the box.
func TestTaskCheckBoxCenteredOnLowercase(t *testing.T) {
	red := style.RGB(255, 0, 0)
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 40, 24)))

	type itemCheck struct {
		label        string
		wrapped      bool
		firstLineHas string
		line         int
		fontScale    float32
	}
	cases := []struct {
		name  string
		width float32
		src   string
		theme *Theme
		items []itemCheck
	}{
		{
			name:  "plain item",
			width: 400,
			src:   "- [x] plain task\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "plain task", line: 1}},
		},
		{
			name:  "wrapped item",
			width: 220,
			src:   "- [x] a long task item that wraps across multiple lines in a narrow view\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "a long task item that wraps across multiple lines in a narrow view", wrapped: true, line: 1}},
		},
		{
			name:  "nested list below",
			width: 400,
			src:   "- [x] parent item\n  - [x] child item\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{
				{label: "parent item", line: 1},
				{label: "child item", line: 2},
			},
		},
		{
			name:  "quote and picture below",
			width: 400,
			src:   "- [x] item with blocks\n\n  > a nested quote\n\n  ![pic](attachment:1)\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "item with blocks", line: 1}},
		},
		{
			name:  "task in a quote",
			width: 400,
			src:   "> - [x] quoted task\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "quoted task", line: 1}},
		},
		{
			name:  "larger font and tall line height",
			width: 400,
			src:   "- [x] tall line task\n",
			theme: &Theme{FontSize: 22, LineHeight: 1.9, Checkbox: red},
			items: []itemCheck{{label: "tall line task", line: 1}},
		},
		{
			name:  "tight line height",
			width: 400,
			src:   "- [x] tight line task\n",
			theme: &Theme{FontSize: 16, LineHeight: 1.0, Checkbox: red},
			items: []itemCheck{{label: "tight line task", line: 1}},
		},
		{
			name:  "monospace font",
			width: 400,
			src:   "- [x] mono task\n",
			theme: &Theme{Font: "monospace", FontSize: 16, LineHeight: 1.6, Checkbox: red},
			items: []itemCheck{{label: "mono task", line: 1}},
		},
		{
			name:  "emoji fallback under Courier New",
			width: 400,
			src:   "- [x] 😀 hi\n",
			theme: &Theme{Font: "Courier New", FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "😀 hi", line: 1}},
		},
		{
			name:  "CJK fallback under Courier New",
			width: 400,
			src:   "- [x] 日本語のタスク\n",
			theme: &Theme{Font: "Courier New", FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "日本語のタスク", line: 1}},
		},
		{
			name:  "emoji fallback under default font",
			width: 400,
			src:   "- [x] 😀 hi\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "😀 hi", line: 1}},
		},
		{
			name:  "CJK fallback under default font",
			width: 400,
			src:   "- [x] 日本語のタスク\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "日本語のタスク", line: 1}},
		},
		{
			name:  "wrapped first line with CJK under Courier New",
			width: 240,
			src:   "- [x] this is a 長い文句 that lasts over a single line in a narrow view\n",
			theme: &Theme{Font: "Courier New", FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "this is a 長い文句 that lasts over a single line in a narrow view", wrapped: true, firstLineHas: "長い文句", line: 1}},
		},
		{
			name:  "wrapped first line with CJK under default font",
			width: 220,
			src:   "- [x] this is a 長い文句 that lasts over a single line in a narrow view\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "this is a 長い文句 that lasts over a single line in a narrow view", wrapped: true, firstLineHas: "長い文句", line: 1}},
		},
		{
			name:  "task in a footnote",
			width: 400,
			src:   "See note.[^1]\n\n[^1]:\n    - [x] footnote task\n",
			theme: &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red},
			items: []itemCheck{{label: "footnote task", line: 4, fontScale: 0.875}},
		},
	}

	assertCentered := func(t *testing.T, tt *ui.Tester, c *ui.Context, v *ViewElement, item itemCheck) ui.Rect {
		t.Helper()
		cb, ok := tt.AccessByRole(ui.RoleCheckBox, item.label)
		if !ok {
			t.Fatalf("no check box labeled %q", item.label)
		}
		para, ok := taskParagraphBounds(v.st, item.label)
		if !ok {
			t.Fatalf("no paragraph for %q", item.label)
		}
		th := v.st.th
		fontSize := th.FontSize
		if item.fontScale > 0 {
			fontSize *= item.fontScale
		}
		textAttr := style.Of(style.Font(th.Font), style.FontSize(fontSize), style.LineHeight(th.LineHeight))
		layout := c.ShapeText(item.label, textAttr, para.W)
		if len(layout.Lines) == 0 {
			t.Fatalf("no shaped lines for %q", item.label)
		}
		if item.wrapped && len(layout.Lines) < 2 {
			t.Fatalf("%q did not wrap (%d line at width %.1f)", item.label, len(layout.Lines), para.W)
		}
		if item.firstLineHas != "" {
			line0 := string([]rune(item.label)[layout.Lines[0].Start:layout.Lines[0].End])
			if !strings.Contains(line0, item.firstLineHas) {
				t.Fatalf("first line %q does not contain %q", line0, item.firstLineHas)
			}
		}
		_, xHeight := c.TextSystem().Heights(text.Style{Family: th.Font, Size: fontSize})
		wantCenter := para.Y + layout.Lines[0].Baseline - xHeight/2

		boxCenter := cb.Bounds.Y + cb.Bounds.H/2
		if diff := math.Abs(float64(boxCenter) - float64(wantCenter)); diff > 0.5 {
			t.Errorf("%q: check box center %.2f, first line lowercase center %.2f (diff %.2f > 0.5 DIP; box=%+v, para=%+v, baseline=%.2f, xHeight=%.2f)",
				item.label, boxCenter, wantCenter, diff, cb.Bounds, para, layout.Lines[0].Baseline, xHeight)
		}

		drawn, ok := redRectNear(tt.Image(), cb.Bounds)
		if !ok {
			t.Fatalf("%q: no red check box pixels drawn near %+v", item.label, cb.Bounds)
		}
		drawnCenter := (float32(drawn.Min.Y) + float32(drawn.Max.Y)) / 2
		if diff := math.Abs(float64(drawnCenter - wantCenter)); diff > 0.5 {
			t.Errorf("%q: drawn check box center %.2f, first line lowercase center %.2f (diff %.2f > 0.5 DIP; drawn=%v)",
				item.label, drawnCenter, wantCenter, diff, drawn)
		}
		return cb.Bounds
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var clicked []int
			o := &Options{
				Theme: tc.theme,
				OnTask: func(line int, _ bool) {
					clicked = append(clicked, line)
				},
			}
			o.SetImage("attachment:1", bmp)

			var c *ui.Context
			var v *ViewElement
			tt := ui.NewTester(func() {
				c = ui.Current()
				v = View(tc.src, o)
			}, tc.width, 400)
			defer tt.Close()
			tt.Frame()

			for i, item := range tc.items {
				bounds := assertCentered(t, tt, c, v, item)
				tt.ClickAt(bounds.Center())
				if len(clicked) != i+1 || clicked[i] != item.line {
					t.Errorf("%q: click at box center %v reported %v, want line %d", item.label, bounds.Center(), clicked, item.line)
				}
			}
			if u := tt.Untracked(); len(u) != 0 {
				t.Errorf("untracked reads: %v", u)
			}
		})
	}

	t.Run("does not shift content, non-task siblings, or nested blocks", func(t *testing.T) {
		th := &Theme{Font: "Courier New", FontSize: 14, LineHeight: 1.5, Checkbox: red}
		measure := func(src string) (*ViewElement, *ui.Tester) {
			o := &Options{Theme: th}
			o.SetImage("attachment:1", bmp)
			var v *ViewElement
			tt := ui.NewTester(func() { v = View(src, o) }, 400, 400)
			tt.Frame()
			return v, tt
		}

		// Mixed list vs all-plain list: neither the task's own paragraph nor
		// its non-task siblings' paragraphs or markers move.
		vPlain, ttPlain := measure("- first plain\n- second item\n- third plain\n")
		defer ttPlain.Close()
		vMixed, ttMixed := measure("- first plain\n- [x] second item\n- third plain\n")
		defer ttMixed.Close()
		for _, label := range []string{"first plain", "second item", "third plain"} {
			p1, ok1 := taskParagraphBounds(vPlain.st, label)
			p2, ok2 := taskParagraphBounds(vMixed.st, label)
			if !ok1 || !ok2 {
				t.Fatalf("missing paragraph %q (plain=%v mixed=%v)", label, ok1, ok2)
			}
			if math.Abs(float64(p1.Y-p2.Y)) > 0.01 {
				t.Errorf("paragraph %q moved: plain Y=%.2f, mixed Y=%.2f", label, p1.Y, p2.Y)
			}
		}
		// Non-task sibling items keep the exact same item bounds.
		plainItems := vPlain.st.root.kidRows()[0].kidRows()
		mixedItems := vMixed.st.root.kidRows()[0].kidRows()
		for _, idx := range []int{0, 2} {
			b1, b2 := plainItems[idx].el.Bounds(), mixedItems[idx].el.Bounds()
			if math.Abs(float64(b1.Y-b2.Y)) > 0.01 || math.Abs(float64(b1.H-b2.H)) > 0.01 {
				t.Errorf("non-task sibling %d bounds changed: plain=%+v, mixed=%+v", idx, b1, b2)
			}
		}

		// Nested quote and image below a task's first paragraph stay put.
		vPlainBlocks, ttPlainBlocks := measure("- item with blocks\n\n  > a nested quote\n\n  ![pic](attachment:1)\n")
		defer ttPlainBlocks.Close()
		vTaskBlocks, ttTaskBlocks := measure("- [x] item with blocks\n\n  > a nested quote\n\n  ![pic](attachment:1)\n")
		defer ttTaskBlocks.Close()
		for _, label := range []string{"item with blocks", "a nested quote"} {
			p1, ok1 := taskParagraphBounds(vPlainBlocks.st, label)
			p2, ok2 := taskParagraphBounds(vTaskBlocks.st, label)
			if !ok1 || !ok2 {
				t.Fatalf("missing paragraph %q", label)
			}
			if math.Abs(float64(p1.Y-p2.Y)) > 0.01 {
				t.Errorf("nested block %q moved: plain Y=%.2f, task Y=%.2f", label, p1.Y, p2.Y)
			}
		}

		// A task whose first block is a tall standalone image or multi-line
		// quote keeps its check box at the top, not at the block's bottom.
		tall := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 80, 120)))
		oTall := &Options{Theme: th}
		oTall.SetImage("attachment:tall", tall)
		ttTall := ui.NewTester(func() { View("- [x] ![tall](attachment:tall)\n", oTall) }, 400, 300)
		defer ttTall.Close()
		ttTall.Frame()
		boxes := checkBoxes(ttTall)
		if len(boxes) != 1 || boxes[0].Bounds.Y > 1 {
			t.Errorf("image-first task check box dropped from top: %+v", boxes)
		}

		ttQuote := ui.NewTester(func() {
			View("- [x] > line 1\n  > line 2\n  > line 3\n", &Options{Theme: th})
		}, 400, 300)
		defer ttQuote.Close()
		ttQuote.Frame()
		boxes = checkBoxes(ttQuote)
		if len(boxes) != 1 || boxes[0].Bounds.Y > 1 {
			t.Errorf("quote-first task check box dropped from top: %+v", boxes)
		}
	})

	t.Run("heading task uses heading size rather than list base", func(t *testing.T) {
		th := &Theme{FontSize: 14, LineHeight: 1.5, Checkbox: red}
		src := "See note.[^1]\n\n[^1]:\n    - [x] # Heading task\n"
		var c *ui.Context
		var v *ViewElement
		tt := ui.NewTester(func() {
			c = ui.Current()
			v = View(src, &Options{Theme: th, OnTask: func(int, bool) {}})
		}, 400, 300)
		defer tt.Close()
		tt.Frame()
		boxes := checkBoxes(tt)
		if len(boxes) != 1 {
			t.Fatalf("check boxes %+v, want one", boxes)
		}
		var para ui.Rect
		ok := false
		for _, n := range v.st.elems {
			if n.row == nil || n.row.pass != v.st.pass || n.chunk != nil || n.image != nil {
				continue
			}
			if v.st.doc.Block(n.row.i).Kind == parser.Heading && parser.PlainText(v.st.doc.Inlines(n.row.i)) == "Heading task" {
				para, ok = n.el.Bounds(), true
			}
		}
		if !ok {
			t.Fatalf("no heading in %q", tt.Texts())
		}
		fontSize := v.st.th.FontSize * v.st.th.Headings[0].Size
		layout := c.ShapeText("Heading task", style.Of(style.Font(th.Font), style.FontSize(fontSize), style.LineHeight(th.LineHeight)), para.W)
		if len(layout.Lines) == 0 {
			t.Fatal("no shaped line for heading")
		}
		_, xHeight := c.TextSystem().Heights(text.Style{Family: th.Font, Size: fontSize})
		wantCenter := para.Y + layout.Lines[0].Baseline - xHeight/2
		boxCenter := boxes[0].Bounds.Y + boxes[0].Bounds.H/2
		if diff := math.Abs(float64(boxCenter) - float64(wantCenter)); diff > 0.5 {
			t.Errorf("check box center %.2f, heading lowercase center %.2f (diff %.2f > 0.5 DIP; box=%+v, para=%+v, baseline=%.2f, xHeight=%.2f)",
				boxCenter, wantCenter, diff, boxes[0].Bounds, para, layout.Lines[0].Baseline, xHeight)
		}
		if u := tt.Untracked(); len(u) != 0 {
			t.Errorf("untracked reads: %v", u)
		}
	})

	t.Run("follows fallback text edited onto first line", func(t *testing.T) {
		src := ui.NewSignal("- [x] hi\n")
		o := &Options{Theme: &Theme{Font: "Courier New", FontSize: 14, LineHeight: 1.5, Checkbox: red}}
		var c *ui.Context
		var v *ViewElement
		tt := ui.NewTester(func() {
			c = ui.Current()
			v = View(src, o)
		}, 400, 200)
		defer tt.Close()
		tt.Frame()
		before := assertCentered(t, tt, c, v, itemCheck{label: "hi", line: 1})

		src.Set("- [x] 😀 hi\n")
		tt.Frame()
		after := assertCentered(t, tt, c, v, itemCheck{label: "😀 hi", line: 1})
		if after.Y <= before.Y+1 {
			t.Errorf("check box did not follow taller fallback line: before Y=%.2f, after Y=%.2f", before.Y, after.Y)
		}
		if u := tt.Untracked(); len(u) != 0 {
			t.Errorf("untracked reads: %v", u)
		}
	})

	t.Run("follows theme font size change and keeps focus ring", func(t *testing.T) {
		winTheme := ui.NewSignal(sized(13))
		o := &Options{
			Theme:  &Theme{Checkbox: red},
			OnTask: func(int, bool) {},
		}
		var c *ui.Context
		var v *ViewElement
		tt := ui.NewTester(func() {
			c = ui.Current()
			ui.Effect(func() { c.SetTheme(winTheme.Get()) })
			v = View("- [x] dynamic size\n", o)
		}, 400, 300)
		defer tt.Close()
		tt.Frame()
		assertCentered(t, tt, c, v, itemCheck{label: "dynamic size", line: 1})

		winTheme.Set(sized(24))
		tt.Frame()
		bounds := assertCentered(t, tt, c, v, itemCheck{label: "dynamic size", line: 1})

		before := tt.Image()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		cb, ok := tt.AccessByRole(ui.RoleCheckBox, "dynamic size")
		if !ok || !cb.Focused {
			t.Fatalf("Tab did not focus check box: %+v", cb)
		}
		after := tt.Image()
		if !focusRingChanged(before, after, bounds) {
			t.Errorf("no focus ring pixels painted around focused check box %+v", bounds)
		}
	})
}

func taskParagraphBounds(st *viewState, label string) (ui.Rect, bool) {
	for _, n := range st.elems {
		if n.row == nil || n.row.pass != st.pass || n.chunk != nil || n.image != nil {
			continue
		}
		if st.doc.Block(n.row.i).Kind != parser.Paragraph {
			continue
		}
		if parser.PlainText(st.doc.Inlines(n.row.i)) == label {
			return n.el.Bounds(), true
		}
	}
	return ui.Rect{}, false
}

func redRectNear(img *image.RGBA, near ui.Rect) (image.Rectangle, bool) {
	b := img.Bounds()
	minX := max(b.Min.X, int(math.Floor(float64(near.X)))-2)
	maxX := min(b.Max.X, int(math.Ceil(float64(near.X+near.W)))+2)
	minY := max(b.Min.Y, int(math.Floor(float64(near.Y)))-2)
	maxY := min(b.Max.Y, int(math.Ceil(float64(near.Y+near.H)))+2)
	var out image.Rectangle
	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G < 60 && c.B < 60 {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return out, !out.Empty()
}

func focusRingChanged(before, after *image.RGBA, box ui.Rect) bool {
	b := before.Bounds()
	x0 := max(b.Min.X, int(math.Floor(float64(box.X)))-5)
	x1 := min(b.Max.X, int(math.Ceil(float64(box.X+box.W)))+5)
	y0 := max(b.Min.Y, int(math.Floor(float64(box.Y)))-5)
	y1 := min(b.Max.Y, int(math.Ceil(float64(box.Y+box.H)))+5)
	inX0, inX1 := int(math.Floor(float64(box.X))), int(math.Ceil(float64(box.X+box.W)))
	inY0, inY1 := int(math.Floor(float64(box.Y))), int(math.Ceil(float64(box.Y+box.H)))
	changed := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if x >= inX0 && x < inX1 && y >= inY0 && y < inY1 {
				continue
			}
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	return changed > 0
}
