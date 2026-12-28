package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestAccentMark: where a control draws the accent as a mark on the page
// (a focused field's border, a link, a switch's track, a progress bar's
// fill, a tab's underline) it draws the theme's AccentMark, and Accent
// while that is left zero; where text sits on the accent (a primary
// button, a checked box) it stays Accent either way. The touch
// selection's handles are TestTouchTextHandleColour's.
func TestAccentMark(t *testing.T) {
	mark := style.Hex("#d6249f")
	// at is the pixel at x, y of the window.
	at := func(tt *Tester, x, y float32) style.Color {
		p := tt.Image().RGBAAt(int(x), int(y))
		return style.RGB(p.R, p.G, p.B)
	}
	// has reports whether a pixel of r is c: text is drawn in antialiased
	// strokes, whose cores are its color.
	has := func(tt *Tester, r Rect, c style.Color) bool {
		img := tt.Image()
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				p := img.RGBAAt(x, y)
				if sameRGB(style.RGB(p.R, p.G, p.B), c) {
					return true
				}
			}
		}
		return false
	}
	on := NewSignal(true)
	tab := NewSignal(0)
	for _, tc := range []struct {
		name string
		// build makes the content; look returns the color it paints
		// where the accent shows, and whether it is a mark.
		build  func()
		look   func(tt *Tester, want style.Color) bool
		ground bool
	}{
		{
			name:  "a focused text input's border",
			build: func() { TextInput(NewSignal("")).Label("Name").Style(style.Width(200)) },
			look: func(tt *Tester, want style.Color) bool {
				if err := tt.Focus("Name"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				r := box(t, tt, "Name")
				// The left border, a DIP wide, in the middle of the field.
				return sameRGB(at(tt, r.X+0.5, r.Y+r.H/2), want)
			},
		},
		{
			name:  "a switch's on-track",
			build: func() { Switch(on, "").Label("Wi-Fi") },
			look: func(tt *Tester, want style.Color) bool {
				r := box(t, tt, "Wi-Fi")
				// The track's left end, away from the knob at the right.
				return sameRGB(at(tt, r.X+r.H/2, r.Y+r.H/2), want)
			},
		},
		{
			name:  "a link's text",
			build: func() { Link("Documentation", "https://example.com").Label("Docs") },
			look: func(tt *Tester, want style.Color) bool {
				return has(tt, box(t, tt, "Docs"), want)
			},
		},
		{
			name:  "a tab's underline",
			build: func() { Tabs(tab, "General", "Advanced") },
			look: func(tt *Tester, want style.Color) bool {
				r := box(t, tt, "General")
				return sameRGB(at(tt, r.X+r.W/2, r.Y+r.H-1), want)
			},
		},
		{
			name:  "a progress bar's fill",
			build: func() { ProgressBar(0.5).Label("Quota").Style(style.Width(200)) },
			look: func(tt *Tester, want style.Color) bool {
				r := box(t, tt, "Quota")
				return sameRGB(at(tt, r.X+r.W/4, r.Y+r.H/2), want)
			},
		},
		{
			name:   "a primary button's ground",
			build:  func() { PrimaryButton("Save") },
			ground: true,
			look: func(tt *Tester, want style.Color) bool {
				r := box(t, tt, "Save")
				return sameRGB(at(tt, r.X+3, r.Y+3), want)
			},
		},
		{
			name:   "a checked box's ground",
			build:  func() { Checkbox(NewSignal(true), "Agree") },
			ground: true,
			look: func(tt *Tester, want style.Color) bool {
				r := box(t, tt, "Agree")
				return sameRGB(at(tt, r.X+1.5, r.Y+r.H/2-5), want)
			},
		},
	} {
		for _, set := range []bool{true, false} {
			name := tc.name + ", left zero"
			if set {
				name = tc.name + ", set"
			}
			t.Run(name, func(t *testing.T) {
				th := LightTheme()
				if set {
					th.AccentMark = mark
				}
				tt := NewTester(func() {
					Current().SetTheme(th)
					Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(tc.build)
				}, 400, 300)
				t.Cleanup(tt.Close)
				// A mark is the field's when it is set, else the accent; a
				// ground is the accent either way.
				want := th.Resolve(th.Accent)
				if set && !tc.ground {
					want = mark
				}
				if !tc.look(tt, want) {
					t.Errorf("does not paint %v (AccentMark set %v, Accent %v)", want, set, th.Resolve(th.Accent))
				}
				if set && tc.ground && tc.look(tt, mark) {
					t.Errorf("a ground paints the AccentMark")
				}
			})
		}
	}
}

// TestAccentMarkFadesWithTheAccent: a window not drawn active fades the
// marks with the accent, a set AccentMark too.
func TestAccentMarkFadesWithTheAccent(t *testing.T) {
	th := LightTheme()
	th.AccentMark = style.Hex("#d6249f")
	d := dimmed(th)
	if want := th.Resolve(th.InactiveAccent); d.AccentMark != want || d.Accent != want {
		t.Errorf("the dimmed theme's mark is %v and accent %v, want %v", d.AccentMark, d.Accent, want)
	}
}
