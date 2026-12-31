package text

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// minikinHost is a clusterHost that lays words out as Android's does: every
// character 10 DIPs wide, but for the ligatures its font makes, standard
// ligatures "fi", "fl" and "ffi", and the symbols "->", "=>", "<-" and
// "-->", which HarfBuzz shapes into one glyph of the width in ligatures.
// Minikin puts that glyph's whole advance on the first UTF-16 unit of its
// cluster and 0 on the others (LayoutCore.cpp, mAdvances[clusterBaseIndex]
// += advance), and the host's pens sum them as paintEngine does
// (penPositions).
type minikinHost struct {
	font1 *Font
}

// ligatures are the joined texts, and the width each draws.
var ligatures = map[string]float32{"fi": 14, "fl": 15, "ffi": 22, "->": 15, "=>": 15, "<-": 15, "-->": 22}

func (h *minikinHost) font(style Style) *Font {
	if h.font1 == nil {
		h.font1 = &Font{Size: 16}
	}
	return h.font1
}

// advances returns Paint.getTextRunAdvances of text: for each UTF-16 unit.
func (h *minikinHost) advances(text []rune) []float64 {
	var out []float64
	for i := 0; i < len(text); {
		n := 0
		for l := range ligatures {
			if len(l) > n && strings.HasPrefix(string(text[i:]), l) {
				n = len(l)
			}
		}
		if n > 0 {
			out = append(out, float64(ligatures[string(text[i:i+n])]))
			out = append(out, make([]float64, n-1)...)
			i += n
			continue
		}
		// A zero width space has no width; the rest are 10 wide.
		w := 10.0
		if text[i] == 0x200B {
			w = 0
		}
		out = append(out, w)
		if utf16.RuneLen(text[i]) == 2 {
			out = append(out, 0)
		}
		i++
	}
	return out
}

func (h *minikinHost) measure(f *Font, text string, noKern bool) float32 {
	var w float32
	for _, a := range h.advances([]rune(text)) {
		w += float32(a)
	}
	return w
}

func (h *minikinHost) pens(f *Font, text []rune, bounds []int, noKern bool) []float32 {
	return penPositions(text, bounds, h.advances(text))
}

// shapedGlyphs returns the texts of the glyphs of the one line of text, and
// where each starts.
func shapedGlyphs(t *testing.T, text string, spans []Span, style Style) (texts []string, xs, advs []float32) {
	t.Helper()
	var e clusterEngine
	e.init(&minikinHost{})
	lines := e.shape([]rune(text), style, spans, 0, false, false)
	if len(lines) != 1 {
		t.Fatalf("%q: %d lines, want 1", text, len(lines))
	}
	for _, r := range lines[0].runs {
		for _, g := range r.glyphs {
			texts = append(texts, e.glyphs.texts[g.ID])
			xs = append(xs, g.X)
			advs = append(advs, g.Advance)
		}
	}
	return
}

func sameStrings(a, b []string) bool {
	return strings.Join(a, "\x00") == strings.Join(b, "\x00") && len(a) == len(b)
}

func sameFloats(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A ligature the host shapes into one glyph is drawn as one glyph holding
// its text, as wide as the host makes it, and the next character follows:
// drawn apart, the hyphen of "->" was left with a gap and a plain ">" drew
// over the next letter.
func TestClusterLigatureIsDrawnAsOneGlyphAndTheNextCharacterFollowsIt(t *testing.T) {
	for _, c := range []struct {
		text  string
		glyph []string
		x     []float32
		adv   []float32
	}{
		{"A -> B", []string{"A", " ", "->", " ", "B"}, []float32{0, 10, 20, 35, 45}, []float32{10, 10, 15, 10, 10}},
		{"a=>b", []string{"a", "=>", "b"}, []float32{0, 10, 25}, []float32{10, 15, 10}},
		{"a<-b", []string{"a", "<-", "b"}, []float32{0, 10, 25}, []float32{10, 15, 10}},
		{"x-->y", []string{"x", "-->", "y"}, []float32{0, 10, 32}, []float32{10, 22, 10}},
		{"->->", []string{"->", "->"}, []float32{0, 15}, []float32{15, 15}},
		{"office", []string{"o", "ffi", "c", "e"}, []float32{0, 10, 32, 42}, []float32{10, 22, 10, 10}},
		{"fi fl ffi", []string{"fi", " ", "fl", " ", "ffi"}, []float32{0, 14, 24, 39, 49}, []float32{14, 10, 15, 10, 22}},
		// UAX #14 allows a break after the hyphen of these.
		{"a->b", []string{"a", "->", "b"}, []float32{0, 10, 25}, []float32{10, 15, 10}},
		{"(x-->y)", []string{"(", "x", "-->", "y", ")"}, []float32{0, 10, 20, 42, 52}, []float32{10, 10, 22, 10, 10}},
	} {
		texts, xs, advs := shapedGlyphs(t, c.text, nil, Style{Size: 16})
		if !sameStrings(texts, c.glyph) || !sameFloats(xs, c.x) || !sameFloats(advs, c.adv) {
			t.Errorf("%q drew glyphs %q at %v, advancing %v; want %q at %v, advancing %v", c.text, texts, xs, advs, c.glyph, c.x, c.adv)
		}
	}
}

// What the host does not join stays a glyph a character, to select, put a
// caret between and wrap: ordinary words, and characters of no width of
// their own, a zero width space and a combining mark.
func TestClusterTextWithoutLigaturesStaysOneGlyphAClusterAndNoWidthIsNotJoined(t *testing.T) {
	for _, text := range []string{"a - > b", "a-b>c", "hello", "a\u200Bb", "a\u200B\u200Bb", "e\u0301x"} {
		texts, _, _ := shapedGlyphs(t, text, nil, Style{Size: 16})
		var want []string
		for _, g := range graphemes(text) {
			want = append(want, g)
		}
		if !sameStrings(texts, want) {
			t.Errorf("%q drew glyphs %q, want %q", text, texts, want)
		}
	}
}

// A change of style inside a ligature breaks it, as it does in a TextView,
// whose spans are laid out apart; the letter spacing of the style is added
// to a ligature once for each character it holds.
func TestClusterLigatureBreaksAtAStyleChangeAndTakesLetterSpacing(t *testing.T) {
	texts, xs, _ := shapedGlyphs(t, "a->b", []Span{{End: 2, Features: "x"}}, Style{Size: 16})
	if want := []string{"a", "-", ">", "b"}; !sameStrings(texts, want) || !sameFloats(xs, []float32{0, 10, 20, 30}) {
		t.Errorf("a style change inside -> drew glyphs %q at %v, want %q apart", texts, xs, want)
	}

	texts, xs, advs := shapedGlyphs(t, "a->b", nil, Style{Size: 16, LetterSpacing: 2})
	if want := []string{"a", "->", "b"}; !sameStrings(texts, want) || !sameFloats(xs, []float32{0, 12, 31}) || !sameFloats(advs, []float32{12, 19, 12}) {
		t.Errorf("letter spacing drew glyphs %q at %v advancing %v, want %q at [0 12 31] advancing [12 19 12]", texts, xs, advs, want)
	}
}

// A line breaks around a ligature, never inside it, whether or not
// UAX #14 allows a break there ("a->b" may break after the hyphen).
func TestClusterLigatureIsNotSplitByAWrappedLine(t *testing.T) {
	var e clusterEngine
	e.init(&minikinHost{})
	lines := e.shape([]rune("a->b"), Style{Size: 16}, nil, 25, false, false)
	var got [][]string
	for _, ln := range lines {
		var texts []string
		for _, r := range ln.runs {
			for _, g := range r.glyphs {
				texts = append(texts, e.glyphs.texts[g.ID])
			}
		}
		got = append(got, texts)
	}
	if len(got) != 2 || !sameStrings(got[0], []string{"a", "->"}) || !sameStrings(got[1], []string{"b"}) {
		t.Errorf("a->b wrapped to %q, want [a ->] and [b]", got)
	}
}

// A standard ligature is never split at a line's end, whether it lands
// there by a break opportunity before it or because the line is narrower
// than its word.
func TestClusterStandardLigatureIsNotSplitAtLineEnd(t *testing.T) {
	for _, c := range []struct {
		text  string
		width float32
		lines [][]string
	}{
		{"a fi", 30, [][]string{{"a", " "}, {"fi"}}},
		{"xfi", 20, [][]string{{"x"}, {"fi"}}},
	} {
		var e clusterEngine
		e.init(&minikinHost{})
		lines := e.shape([]rune(c.text), Style{Size: 16}, nil, c.width, false, false)
		var got [][]string
		for _, ln := range lines {
			var texts []string
			for _, r := range ln.runs {
				for _, g := range r.glyphs {
					texts = append(texts, e.glyphs.texts[g.ID])
				}
			}
			got = append(got, texts)
		}
		if len(got) != len(c.lines) {
			t.Errorf("%q at %v wrapped to %q, want %q", c.text, c.width, got, c.lines)
			continue
		}
		for i := range got {
			if !sameStrings(got[i], c.lines[i]) {
				t.Errorf("%q at %v wrapped to %q, want %q", c.text, c.width, got, c.lines)
				break
			}
		}
	}
}

// graphemes splits text as clusterEngine does.
func graphemes(text string) []string {
	var e clusterEngine
	e.init(&minikinHost{})
	r := []rune(text)
	e.seg.Init(r)
	var out []string
	for it := e.seg.GraphemeIterator(); it.Next(); {
		out = append(out, string(it.Grapheme().Text))
	}
	return out
}
