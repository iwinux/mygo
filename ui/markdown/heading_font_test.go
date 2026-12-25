package markdown

import (
	"bytes"
	"image"
	"sync"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var headingFontOnce sync.Once

const (
	headingTestSans = "MyGo Markdown Heading Test Sans"
	headingTestMono = "MyGo Markdown Heading Test Mono"
)

func registerHeadingTestFonts(t *testing.T) {
	t.Helper()
	var regErr error
	headingFontOnce.Do(func() {
		if err := ui.RegisterFont(goregular.TTF, headingTestSans); err != nil {
			regErr = err
			return
		}
		if err := ui.RegisterFont(gomono.TTF, headingTestMono); err != nil {
			regErr = err
		}
	})
	if regErr != nil {
		t.Fatal(regErr)
	}
}

func cropPix(img *image.RGBA, y0, y1 int) []byte {
	b := img.Bounds()
	y0 = max(y0, b.Min.Y)
	y1 = min(y1, b.Max.Y)
	if y1 <= y0 {
		return nil
	}
	w := b.Dx() * 4
	out := make([]byte, (y1-y0)*w)
	for y := y0; y < y1; y++ {
		off := (y-b.Min.Y)*img.Stride + (b.Min.X-b.Min.X)*4
		copy(out[(y-y0)*w:(y-y0+1)*w], img.Pix[off:off+w])
	}
	return out
}

func TestHeadingFontResolveAndSpans(t *testing.T) {
	win := *ui.LightTheme()
	win.Font = headingTestSans
	def := DefaultTheme(&win)

	// Unset HeadingStyle.Font inherits Theme.Font.
	got := resolve(&Theme{Font: "Georgia"}, def)
	for i, h := range got.Headings {
		if h.Font != "Georgia" {
			t.Errorf("Headings[%d].Font = %q, want %q", i, h.Font, "Georgia")
		}
	}

	// Nil theme inherits the window theme's font on headings too.
	gotNil := resolve(nil, def)
	for i, h := range gotNil.Headings {
		if h.Font != headingTestSans {
			t.Errorf("nil theme Headings[%d].Font = %q, want %q", i, h.Font, headingTestSans)
		}
	}

	// Setting one heading level's Font overrides only that level.
	th := &Theme{Font: headingTestSans}
	th.Headings[0].Font = headingTestMono
	gotOverride := resolve(th, def)
	if gotOverride.Headings[0].Font != headingTestMono {
		t.Errorf("Headings[0].Font = %q, want %q", gotOverride.Headings[0].Font, headingTestMono)
	}
	for i := 1; i < len(gotOverride.Headings); i++ {
		if gotOverride.Headings[i].Font != headingTestSans {
			t.Errorf("Headings[%d].Font = %q, want %q", i, gotOverride.Headings[i].Font, headingTestSans)
		}
	}

	// Heading text spans take HeadingStyle.Font, inline code keeps CodeFont,
	// and body paragraphs keep Theme.Font.
	spans := spansOf(t, "# Heading `code`\n\nBody text\n", &Options{Theme: th})
	var headingSpan, codeSpan, bodySpan *linkedSpan
	for i := range spans {
		switch spans[i].Text {
		case "Heading ":
			headingSpan = &spans[i]
		case "code":
			codeSpan = &spans[i]
		case "Body text":
			bodySpan = &spans[i]
		}
	}
	if headingSpan == nil || codeSpan == nil || bodySpan == nil {
		t.Fatalf("missing spans in %+v", spans)
	}
	if f := style.Resolve(headingSpan.Style).Font(); f != headingTestMono {
		t.Errorf("heading span font = %q, want %q", f, headingTestMono)
	}
	if f := style.Resolve(codeSpan.Style).Font(); f != gotOverride.CodeFont {
		t.Errorf("heading inline code font = %q, want %q", f, gotOverride.CodeFont)
	}
	if f := style.Resolve(bodySpan.Style).Font(); f != "" && f != headingTestSans {
		t.Errorf("body span font = %q, want empty or %q", f, headingTestSans)
	}
}

func TestHeadingFontRendersAndUpdates(t *testing.T) {
	registerHeadingTestFonts(t)
	const doc = "# iiiWWW\n\niiiWWW\n"

	render := func(th *Theme) (*image.RGBA, ui.Rect, float32) {
		tt := ui.NewTester(func() {
			View(doc, &Options{Theme: th})
		}, 400, 300)
		defer tt.Close()
		tt.Frame()
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 400
		h, ok := tt.AccessByRole(ui.RoleHeading, "iiiWWW")
		if !ok {
			t.Fatalf("heading not found in %+v", tt.AccessAll())
		}
		return img, h.Bounds, scale
	}

	allSans := &Theme{Font: headingTestSans, FontSize: 16}
	allMono := &Theme{Font: headingTestMono, FontSize: 16}
	mixed := &Theme{Font: headingTestSans, FontSize: 16}
	mixed.Headings[0].Font = headingTestMono

	imgSans, hRect, scale := render(allSans)
	imgMono, _, _ := render(allMono)
	imgMixed, hRectMixed, _ := render(mixed)

	hY0, hY1 := int(hRect.Y*scale), int((hRect.Y+hRect.H)*scale)+2
	hMY0, hMY1 := int(hRectMixed.Y*scale), int((hRectMixed.Y+hRectMixed.H)*scale)+2
	if bytes.Equal(cropPix(imgMixed, hMY0, hMY1), cropPix(imgSans, hY0, hY1)) {
		t.Errorf("heading with HeadingStyle.Font=%q rendered identically to Theme.Font=%q", headingTestMono, headingTestSans)
	}
	if !bytes.Equal(cropPix(imgMixed, hMY0, hMY1), cropPix(imgMono, hMY0, hMY1)) {
		t.Errorf("heading with HeadingStyle.Font=%q did not match view with Theme.Font=%q", headingTestMono, headingTestMono)
	}
	bodyStart := max(hY1, hMY1) + 4
	bodyEnd := int(250 * scale)
	if !bytes.Equal(cropPix(imgMixed, bodyStart, bodyEnd), cropPix(imgSans, bodyStart, bodyEnd)) {
		t.Errorf("body text changed when only HeadingStyle.Font was set")
	}
	if bytes.Equal(cropPix(imgMixed, bodyStart, bodyEnd), cropPix(imgMono, bodyStart, bodyEnd)) {
		t.Errorf("body text unexpectedly rendered in monospace")
	}

	// Changing HeadingStyle.Font updates the view.
	headingFont := ui.NewSignal(headingTestSans)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			th := &Theme{Font: headingTestSans, FontSize: 16}
			th.Headings[0].Font = headingFont.Get()
			View(doc, &Options{Theme: th})
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()
	before := append([]byte(nil), tt.Image().Pix...)

	headingFont.Set(headingTestMono)
	tt.Frame()
	after := append([]byte(nil), tt.Image().Pix...)
	if bytes.Equal(before, after) {
		t.Errorf("changing HeadingStyle.Font did not update rendered view")
	}
	if !bytes.Equal(after, imgMixed.Pix) {
		t.Errorf("updated view pixels do not match fresh view with HeadingStyle.Font=%q", headingTestMono)
	}

	// Changing the window theme updates inherited heading levels while
	// keeping an explicit HeadingStyle.Font pinned (layout-cache check in wear).
	winTheme := ui.NewSignal(func() *ui.Theme {
		th := *ui.LightTheme()
		th.Font = headingTestSans
		th.FontSize = 16
		return &th
	}())
	pinned := &Theme{FontSize: 16}
	pinned.Headings[0].Font = headingTestMono
	wt := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() { c.SetTheme(winTheme.Get()) })
		View("# H1 iiiWWW\n\n## H2 iiiWWW\n", &Options{Theme: pinned})
	}, 400, 300)
	defer wt.Close()
	wt.Frame()
	wBefore := append([]byte(nil), wt.Image().Pix...)

	th2 := *ui.LightTheme()
	th2.Font = headingTestMono
	th2.FontSize = 16
	winTheme.Set(&th2)
	wt.Frame()
	wAfter := append([]byte(nil), wt.Image().Pix...)
	if bytes.Equal(wBefore, wAfter) {
		t.Errorf("changing window theme font did not re-layout inherited heading")
	}
	// Verify H1 stayed pinned in headingTestMono while H2 updated.
	h1, ok1 := wt.AccessByRole(ui.RoleHeading, "H1 iiiWWW")
	h2, ok2 := wt.AccessByRole(ui.RoleHeading, "H2 iiiWWW")
	if !ok1 || !ok2 {
		t.Fatalf("headings not found: ok1=%v ok2=%v", ok1, ok2)
	}
	wScale := float32(wt.Image().Bounds().Dx()) / 400
	beforeImg := &image.RGBA{Pix: wBefore, Stride: wt.Image().Stride, Rect: wt.Image().Rect}
	afterImg := wt.Image()
	if !bytes.Equal(
		cropPix(beforeImg, int(h1.Bounds.Y*wScale), int((h1.Bounds.Y+h1.Bounds.H)*wScale)),
		cropPix(afterImg, int(h1.Bounds.Y*wScale), int((h1.Bounds.Y+h1.Bounds.H)*wScale)),
	) {
		t.Errorf("pinned H1 changed when window theme font changed")
	}
	if bytes.Equal(
		cropPix(beforeImg, int(h2.Bounds.Y*wScale), int((h2.Bounds.Y+h2.Bounds.H)*wScale)),
		cropPix(afterImg, int(h2.Bounds.Y*wScale), int((h2.Bounds.Y+h2.Bounds.H)*wScale)),
	) {
		t.Errorf("inherited H2 did not change when window theme font changed")
	}
}
