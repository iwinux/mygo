// Text-android runs the text engine's standard-ligature checks where go
// test does not reach: on Android, with its Paint as the shaping host. It
// logs each check, then `text-android: PASS` or `text-android: FAIL`, which
// CI waits for in the system's log:
//
//	go run ./cmd/mygo build -platform android/arm64 internal/text/androidtest
package main

import (
	"fmt"
	"log"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/text"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func main() {
	result := ui.NewSignal("running")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Text on Android", Content: ui.View(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24)).Children(func() {
				ui.Text(func() string { return "text-android: " + result.Get() }).Style(s.FontSize(20))
			})
		})})
		go func() {
			status := "PASS"
			if err := run(); err != nil {
				status = "FAIL"
				log.Printf("text-android: --- FAIL: %v", err)
			}
			mygo.RunOnMain(func() { result.Set(status) })
			log.Printf("text-android: %s", status)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// clusters returns each glyph's text, its start and its rune count.
func clusters(l *text.Layout) (texts []string, starts, runes []int) {
	if l == nil || len(l.Lines) == 0 {
		return nil, nil, nil
	}
	for _, g := range l.Lines[0].Glyphs {
		texts = append(texts, string(l.Runes[g.Cluster:g.Cluster+g.Runes]))
		starts = append(starts, g.Cluster)
		runes = append(runes, g.Runes)
	}
	return texts, starts, runes
}

func shape(s string, st text.Style, width float32) *text.Layout {
	return text.Shared().Shape(text.Params{Text: s, Style: st, Width: width, NoWrap: width <= 0, KeepSpaces: true})
}

func sameInts(a, b []int) bool {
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

func sameStrings(a, b []string) bool {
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

// run checks that Android's Roboto shapes the standard ligatures fi, fl
// and ffi as one cluster each, that the next letters follow the ligature
// with no gap or overlap, that a line never splits one, and that turning
// kerning off keeps them.
func run() error {
	st := text.Style{Size: 20}
	for _, c := range []struct {
		text  string
		texts []string
		start []int
		runes []int
	}{
		{"fi", []string{"fi"}, []int{0}, []int{2}},
		{"fl", []string{"fl"}, []int{0}, []int{2}},
		{"ffi", []string{"ffi"}, []int{0}, []int{3}},
		{"office", []string{"o", "ffi", "c", "e"}, []int{0, 1, 4, 5}, []int{1, 3, 1, 1}},
	} {
		l := shape(c.text, st, 0)
		texts, starts, runes := clusters(l)
		if !sameStrings(texts, c.texts) || !sameInts(starts, c.start) || !sameInts(runes, c.runes) {
			return fmt.Errorf("%q drew glyphs %q at %v with runes %v; want %q at %v with runes %v", c.text, texts, starts, runes, c.texts, c.start, c.runes)
		}
		if len(l.Lines) != 1 {
			return fmt.Errorf("%q drew %d lines, want 1", c.text, len(l.Lines))
		}
		var x float32
		for _, g := range l.Lines[0].Glyphs {
			if math.Abs(float64(g.X-x)) > 0.01 {
				return fmt.Errorf("%q: glyph %q starts at %v, want %v", c.text, string(l.Runes[g.Cluster:g.Cluster+g.Runes]), g.X, x)
			}
			x += g.Advance
		}
		if math.Abs(float64(x-l.Width)) > 0.01 {
			return fmt.Errorf("%q: advances sum to %v, line width is %v", c.text, x, l.Width)
		}
		if kerned, _, _ := clusters(shape(c.text, text.Style{Size: 20, Features: "kern=0"}, 0)); !sameStrings(kerned, c.texts) {
			return fmt.Errorf("%q with kern=0 drew glyphs %q, want %q", c.text, kerned, c.texts)
		}
	}
	// A line breaks before a ligature rather than inside it.
	whole := shape("xfi", st, 0).Width
	l := shape("xfi", st, whole-0.5)
	if len(l.Lines) != 2 {
		return fmt.Errorf("xfi at %v wrapped to %d lines, want 2", whole-0.5, len(l.Lines))
	}
	var lines [][]string
	var lineRunes [][]int
	for _, ln := range l.Lines {
		var ts []string
		var rs []int
		for _, g := range ln.Glyphs {
			ts = append(ts, string(l.Runes[g.Cluster:g.Cluster+g.Runes]))
			rs = append(rs, g.Runes)
		}
		lines = append(lines, ts)
		lineRunes = append(lineRunes, rs)
	}
	if !sameStrings(lines[0], []string{"x"}) || !sameStrings(lines[1], []string{"fi"}) ||
		!sameInts(lineRunes[0], []int{1}) || !sameInts(lineRunes[1], []int{2}) {
		return fmt.Errorf("xfi wrapped to %q with runes %v, want [x] [fi] with runes [[1] [2]]", lines, lineRunes)
	}
	return nil
}
