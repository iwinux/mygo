package editor

import (
	"math"
	"sync"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/egoist/mygo/ui"
)

var fallbackFontOnce sync.Once

const editorFallbackTestSans = "MyGo Editor Fallback Test Sans"

func registerEditorFallbackFont(t *testing.T) {
	t.Helper()
	var regErr error
	fallbackFontOnce.Do(func() {
		regErr = ui.RegisterFont(goregular.TTF, editorFallbackTestSans)
	})
	if regErr != nil {
		t.Fatal(regErr)
	}
}

// TestEditorFontFallbackList proves that Font.Family accepts comma-separated
// fallback lists (as style.Font does via text.familyList) in both the editor's
// main style and LineStyle, so an unavailable choice falls back to the listed
// generic family rather than the proportional system UI font.
func TestEditorFontFallbackList(t *testing.T) {
	registerEditorFallbackFont(t)

	// Reference monospace advance widths.
	ctMono := newEditorTest(t, "", "iW")
	ctMono.st.Font = Font{Family: "monospace", Size: 16}
	ctMono.tt.Frame()
	monoI := ctMono.st.ed.view.widths.of('i')
	monoW := ctMono.st.ed.view.widths.of('W')
	if monoI <= 0 || math.Abs(float64(monoW-monoI)) > 0.05 {
		t.Fatalf("reference monospace advances differ: i=%v W=%v", monoI, monoW)
	}

	// Missing family alone falls back to proportional system UI font.
	ctMissing := newEditorTest(t, "", "iW")
	ctMissing.st.Font = Font{Family: "NoSuchEditorFontXYZ", Size: 16}
	ctMissing.tt.Frame()
	missI := ctMissing.st.ed.view.widths.of('i')
	missW := ctMissing.st.ed.view.widths.of('W')
	if math.Abs(float64(missW-missI)) < 1 {
		t.Fatalf("missing family alone unexpectedly looked monospaced: i=%v W=%v", missI, missW)
	}

	// Missing family with monospace fallback uses monospace, not proportional UI.
	ctFallback := newEditorTest(t, "", "iW\nline2")
	ctFallback.st.Font = Font{Family: "NoSuchEditorFontXYZ, monospace", Size: 16}
	ctFallback.tt.Frame()
	v := &ctFallback.st.ed.view
	fbI := v.widths.of('i')
	fbW := v.widths.of('W')
	if math.Abs(float64(fbW-fbI)) > 0.05 {
		t.Errorf("fallback list %q did not fall back to monospace: i=%v W=%v", ctFallback.st.Font.Family, fbI, fbW)
	}
	if math.Abs(float64(fbI-monoI)) > 0.05 || v.widths.mono <= 0 {
		t.Errorf("fallback list advances (%v, mono=%v) did not match monospace (%v)", fbI, v.widths.mono, monoI)
	}

	// LineStyle with empty Font.Family inherits the editor's fallback list,
	// and a LineStyle with its own fallback list resolves it too.
	ctFallback.st.SetLineStyles([]LineStyle{
		{Line: 0, Font: Font{Size: 20}},
		{Line: 1, Font: Font{Family: "NoSuchLineFontXYZ, monospace", Size: 16}},
	})
	ctFallback.styledFrames()
	l0 := v.line(0).owner
	if got := l0.widths.of('W') - l0.widths.of('i'); math.Abs(float64(got)) > 0.05 {
		t.Errorf("inherited LineStyle fallback list not monospaced: i=%v W=%v", l0.widths.of('i'), l0.widths.of('W'))
	}
	l1 := v.line(1).owner
	if got := l1.widths.of('W') - l1.widths.of('i'); math.Abs(float64(got)) > 0.05 {
		t.Errorf("explicit LineStyle fallback list not monospaced: i=%v W=%v", l1.widths.of('i'), l1.widths.of('W'))
	}

	// When the first family in the list exists, it wins over the fallback.
	ctFallback.st.Font = Font{Family: editorFallbackTestSans + ", monospace", Size: 16}
	ctFallback.st.Refresh()
	ctFallback.tt.Frame()
	firstI := v.widths.of('i')
	firstW := v.widths.of('W')
	if math.Abs(float64(firstW-firstI)) < 1 {
		t.Errorf("available first family %q did not take precedence over monospace: i=%v W=%v", editorFallbackTestSans, firstI, firstW)
	}
}
