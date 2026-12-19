package markdown

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// blockImage returns an image source with a picture for the tests of
// images standing alone on their own lines.
func blockImage() *ui.Bitmap {
	return ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 20, 10)))
}

// A paragraph's image on a line of its own shows as a picture, splitting
// the paragraph's text above and below it, as GitHub draws it.
func TestImagesOnTheirOwnLines(t *testing.T) {
	bmp := blockImage()
	o := &Options{}
	o.SetImage("attachment:1", bmp)
	for _, c := range []struct {
		name, src, above, below string
	}{
		{"after text", "para line\n![x](attachment:1)\n", "para line", ""},
		{"before text", "![x](attachment:1)\nline after\n", "", "line after"},
		{"between text", "before\n![x](attachment:1)\nafter\n", "before", "after"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt := ui.NewTester(func() { View(c.src, o) }, 400, 300)
			tt.Frame()
			img, ok := accessNamed(tt, ui.RoleImage, "x")
			if !ok {
				t.Fatalf("no picture x in %q", tt.Texts())
			}
			if got := strings.Join(tt.Texts(), "\n"); strings.Contains(got, "[x]") {
				t.Errorf("shows the alt text in %q, want a picture", got)
			}
			if c.above != "" {
				r, ok := tt.Find(c.above)
				if !ok {
					t.Fatalf("no %q above the picture in %q", c.above, tt.Texts())
				}
				if img.Bounds.Y < float64(r.Y+r.H) {
					t.Errorf("%q at %+v is not above the picture at %+v", c.above, r, img.Bounds)
				}
			}
			if c.below != "" {
				r, ok := tt.Find(c.below)
				if !ok {
					t.Fatalf("no %q below the picture in %q", c.below, tt.Texts())
				}
				if img.Bounds.Y+img.Bounds.H > float64(r.Y) {
					t.Errorf("%q at %+v is not below the picture at %+v", c.below, r, img.Bounds)
				}
			}
		})
	}
}

// An image within a line of text keeps its description.
func TestImageWithinTextStaysAlt(t *testing.T) {
	o := &Options{}
	o.SetImage("a", blockImage())
	tt := ui.NewTester(func() { View("text ![x](a) text\n", o) }, 400, 200)
	tt.Frame()
	if !tt.HasText("text [x] text") {
		t.Errorf("texts %q, want the description within the line", tt.Texts())
	}
	if _, ok := accessNamed(tt, ui.RoleImage, "x"); ok {
		t.Error("an image within text drew a picture")
	}
}

// Two images on lines of their own show as two pictures, with the text
// around them.
func TestTwoImagesOnTheirOwnLines(t *testing.T) {
	o := &Options{}
	o.SetImage("a", blockImage())
	o.SetImage("b", blockImage())
	tt := ui.NewTester(func() { View("before\n![a](a)\n![b](b)\nafter\n", o) }, 400, 400)
	tt.Frame()
	a, ok := accessNamed(tt, ui.RoleImage, "a")
	if !ok {
		t.Fatalf("no picture a in %q", tt.Texts())
	}
	b, ok := accessNamed(tt, ui.RoleImage, "b")
	if !ok {
		t.Fatalf("no picture b in %q", tt.Texts())
	}
	if a.Bounds.Y >= b.Bounds.Y {
		t.Errorf("picture a at %+v is not above picture b at %+v", a.Bounds, b.Bounds)
	}
	if !tt.HasText("before") || !tt.HasText("after") {
		t.Errorf("texts %q, want the text before and after", tt.Texts())
	}
}

// The soft breaks of a paragraph keep their lines around an image on a
// line of its own, with and without Options.PreserveLineBreaks.
func TestImagesOnTheirOwnLinesPreserveLineBreaks(t *testing.T) {
	o := &Options{}
	o.SetImage("a", blockImage())
	const src = "one\ntwo\n![x](a)\nthree\nfour\n"
	for _, c := range []struct {
		preserve bool
		first    string
		second   string
	}{
		{false, "one two", "three four"},
		{true, "one\ntwo", "three\nfour"},
	} {
		o.PreserveLineBreaks = c.preserve
		tt := ui.NewTester(func() { View(src, o) }, 400, 300)
		tt.Frame()
		if _, ok := accessNamed(tt, ui.RoleImage, "x"); !ok {
			t.Errorf("preserve %v: no picture in %q", c.preserve, tt.Texts())
		}
		if !tt.HasText(c.first) || !tt.HasText(c.second) {
			t.Errorf("preserve %v: texts %q, want %q and %q", c.preserve, tt.Texts(), c.first, c.second)
		}
	}
}

// A task item's image on its continuation line shows as a picture, keeps
// its check box and text, and reports the item's source line.
func TestTaskItemImageOnContinuationLine(t *testing.T) {
	o := &Options{}
	o.SetImage("attachment:1", blockImage())
	var got []taskCall
	o.OnTask = func(line int, checked bool) { got = append(got, taskCall{line, checked}) }
	const src = "Intro.\n\n- [ ] item\n  ![x](attachment:1)\n"
	tt := ui.NewTester(func() { View(src, o) }, 400, 300)
	tt.Frame()
	img, ok := accessNamed(tt, ui.RoleImage, "x")
	if !ok {
		t.Fatalf("no picture x in %q", tt.Texts())
	}
	r, ok := tt.Find("item")
	if !ok {
		t.Fatalf("no item text in %q", tt.Texts())
	}
	if img.Bounds.Y < float64(r.Y+r.H) {
		t.Errorf("the picture at %+v is not below the item at %+v", img.Bounds, r)
	}
	boxes := checkBoxes(tt)
	if len(boxes) != 1 || boxes[0].States&platform.AccessChecked != 0 {
		t.Fatalf("check boxes %+v, want one unchecked", boxes)
	}
	clickBox(tt, boxes[0])
	if want := []taskCall{{3, true}}; !slices.Equal(got, want) {
		t.Errorf("OnTask got %v, want %v", got, want)
	}
}

// Copying a paragraph split around an image still copies its source as
// Markdown.
func TestImageLineParagraphCopyMarkdown(t *testing.T) {
	o := &Options{}
	o.SetImage("attachment:1", blockImage())
	const src = "para line\n![x](attachment:1)\nline after\n"
	tt := ui.NewTester(func() { View(src, o) }, 400, 300)
	tt.Frame()
	r, ok := tt.Find("para line")
	if !ok {
		t.Fatalf("no paragraph text in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	if got := tt.Clipboard(); got != "para line\nline after" {
		t.Errorf("copied text %q, want the paragraph's text", got)
	}
	md, err := tt.ClipboardData().Read(transfer.Markdown)
	if err != nil || string(md) != strings.TrimSuffix(src, "\n") {
		t.Errorf("copied Markdown %q (%v), want %q", md, err, strings.TrimSuffix(src, "\n"))
	}
}

// A finished view keeps the text parts of a split paragraph fixed, and,
// edited in place, draws what a view of the edited text draws: words and
// a link's tip changed in a part, a part gained or lost, and the
// paragraph split or no longer.
func TestSplitParagraphFollowsEditsInAFinishedView(t *testing.T) {
	o := &Options{}
	o.SetImage("attachment:1", blockImage())
	o.SetImage("attachment:2", blockImage())
	// The heading keeps the first character, so edits keep rows (st.gen).
	start := "# Note\n\nabove the [link](https://example.com \"One\")\n![x](attachment:1)\nbelow\n"
	src := ui.NewSignal(start)
	var v *ViewElement
	edited := ui.NewTester(func() { v = View(src, o) }, 400, 300)
	edited.Frame()
	split := 0
	walkRows(v.st.root, func(r *blockRow) {
		if !r.key.split {
			return
		}
		split++
		for _, part := range r.parts.Peek() {
			if part.images {
				continue
			}
			for _, pc := range part.pieces.Peek() {
				if pc.spans != nil || pc.tip != nil || pc.size != nil {
					t.Error("a piece of a split paragraph of a finished view has signals")
				}
			}
		}
	})
	if split != 1 {
		t.Fatalf("%d split paragraphs, want 1", split)
	}
	for _, e := range [][2]string{
		{"above the", "high above the"},
		{"\"One\"", "\"Two\""},
		{"below\n", "below\n![y](attachment:2)\n"},
		{"![x](attachment:1)\n", "![x](attachment:1) ![y](attachment:2)\n"},
		{"\nbelow\n", "\n"},
		{"high above the [link](https://example.com \"Two\")\n", ""},
		{"![x](attachment:1) ![y](attachment:2)\n", "plain ![x](attachment:1)\n"},
		{"plain ![x](attachment:1)\n", "plain\n![x](attachment:1)\nagain\n"},
	} {
		next := strings.Replace(src.Peek(), e[0], e[1], 1)
		if next == src.Peek() {
			t.Fatalf("%q is not in %q", e[0], next)
		}
		src.Set(next)
		edited.Frame()
		edited.Frame()
		fresh := ui.NewTester(func() { View(next, o) }, 400, 300)
		fresh.Frame()
		fresh.Frame()
		if !slices.Equal(edited.Image().Pix, fresh.Image().Pix) {
			t.Errorf("after %q → %q, the edited view draws otherwise than a view of %q", e[0], e[1], next)
		}
	}
}
