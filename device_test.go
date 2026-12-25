//go:build !js

package mygo

import (
	"errors"
	"reflect"
	"testing"

	"github.com/egoist/mygo/internal/mobile/share"
)

// TestDeviceOnDesktop checks what the things a device held in the hand has
// do where there is none: the haptics, the system bars, the orientations
// and a navigation bar's buttons are ignored, the share sheet is refused,
// and the battery is not known.
func TestDeviceOnDesktop(t *testing.T) {
	// Every kind of haptic, asked for and dropped.
	Haptics.Selection()
	Haptics.Light()
	Haptics.Medium()
	Haptics.Heavy()
	Haptics.Success()
	Haptics.Warning()
	Haptics.Error()

	// The system's bars take a style, hide, and come back.
	SystemBars.SetStyle(BarStyleDark)
	SystemBars.SetHidden(true)
	SystemBars.SetHidden(false)

	// The screen may turn as it likes, whatever the app says.
	SetOrientations(OrientationLandscape)

	// On a desktop the share sheet is a window's: none is focused here.
	if FocusedWindow() == nil {
		if err := Share(ShareOptions{Text: "a link"}); !errors.Is(err, ErrNoWindow) {
			t.Errorf("Share = %v, want %v", err, ErrNoWindow)
		}
	}

	// A computer does not know its battery.
	if b := Power.Battery(); b.Level != -1 || b.Charging || b.LowPower {
		t.Errorf("Battery = %+v, want level -1", b)
	}

	// A window without a navigation bar takes no buttons.
	w, _ := testWindow(t, WindowOptions{})
	SetBarItems(w, BarItem{Title: "Probe"})
}

// Shared text stays intact. Only a separate web link or a whole URL fills
// URL; Subject is trimmed and delivers even on its own; files and copy errors
// deliver even without text; and an empty share or a removed listener delivers
// nothing.
func TestOnOpenShare(t *testing.T) {
	var got []IncomingShare
	off := App.OnOpenShare(func(s IncomingShare) { got = append(got, s) })
	defer off()
	onMain(func() {
		openShare(share.Event{})
		openShare(share.Event{Subject: "   "})
		openShare(share.Event{Subject: "  Only subject  "})
		openShare(share.Event{Text: "  ", URL: "content://provider/file"})
		openShare(share.Event{Subject: "  Page Title  ", Text: "  https://example.com/a%20b  "})
		openShare(share.Event{Text: "https://example.com/a and more"})
		openShare(share.Event{Subject: "Note", Text: "title", URL: "http://example.org"})
		openShare(share.Event{URL: "https://example.org"})
		openShare(share.Event{Text: "https://"})
		openShare(share.Event{
			Subject: "  Trip  ",
			Text:    "caption",
			Files:   []string{"/cache/shared/1/a.jpg", "/cache/shared/1/b.png"},
		})
		openShare(share.Event{
			Files:      []string{"/cache/shared/2/ok.jpg"},
			FileErrors: []share.FileError{{Name: "bad.jpg", Error: "permission denied"}},
		})
		openShare(share.Event{
			FileErrors: []share.FileError{{Name: "only.jpg", Error: "cannot open"}},
		})
		off()
		openShare(share.Event{Text: "another"})
	})
	want := []IncomingShare{
		{Subject: "Only subject"},
		{Subject: "Page Title", Text: "  https://example.com/a%20b  ", URL: "https://example.com/a%20b"},
		{Text: "https://example.com/a and more"},
		{Subject: "Note", Text: "title", URL: "http://example.org"},
		{URL: "https://example.org"},
		{Text: "https://"},
		{Subject: "Trip", Text: "caption", Files: []string{"/cache/shared/1/a.jpg", "/cache/shared/1/b.png"}},
		{Files: []string{"/cache/shared/2/ok.jpg"}, FileErrors: []ShareFileError{{Name: "bad.jpg", Error: "permission denied"}}},
		{FileErrors: []ShareFileError{{Name: "only.jpg", Error: "cannot open"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("shares = %+v\nwant   = %+v", got, want)
	}
}
