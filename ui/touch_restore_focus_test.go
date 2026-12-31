package ui

import "testing"

// searchOpening has a text input and a button that opens a dialog, as a
// list's search field and its menu.
func searchOpening(open *Signal[bool]) *Tester {
	q := NewSignal("")
	return NewTester(func() {
		TextInput(q).Label("Search")
		Button("Menu").OnClick(func() { open.Set(true) })
		Dialog(open, func(Element) { Button("Close").OnClick(func() { open.Set(false) }) })
	}, 320, 480)
}

func fingerTap(tt *Tester, label string) {
	r, _ := tt.Find(label)
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
}

// A text input a finger tapped keeps the focus until the finger lifts on
// something else, and a tap that opens an overlay lifts first: what the
// overlay gives back when it closes is that something else, never the
// input, which would raise the keyboard by itself.
func TestTouchOverlayDoesNotGiveTheFocusBackToTheTextInput(t *testing.T) {
	for _, close := range []string{"Escape", "Close"} {
		t.Run(close, func(t *testing.T) {
			open := NewSignal(false)
			tt := searchOpening(open)
			defer tt.Close()

			fingerTap(tt, "Search")
			if !tt.Focused("Search") || !tt.h.input.Active {
				t.Fatalf("a tap did not focus the search: active=%v", tt.h.input.Active)
			}
			fingerTap(tt, "Menu")
			if !open.Peek() {
				t.Fatal("Menu did not open the dialog")
			}
			if close == "Escape" {
				tt.Key(0, KeyEscape)
			} else {
				fingerTap(tt, "Close")
			}
			if open.Peek() {
				t.Fatal("the dialog did not close")
			}
			if tt.Focused("Search") || tt.h.input.Active {
				t.Fatalf("closing the dialog gave the focus back to the search: focused=%v keyboard=%v", tt.Focused("Search"), tt.h.input.Active)
			}
		})
	}
}

// A mouse click moves the focus at once, so the overlay still gives it
// back to the button that opened it, as a keyboard's Escape does.
func TestMouseOverlayGivesTheFocusBackToItsOpener(t *testing.T) {
	open := NewSignal(false)
	tt := searchOpening(open)
	defer tt.Close()

	tt.Click("Search")
	tt.Click("Menu")
	tt.Key(0, KeyEscape)
	if open.Peek() || !tt.Focused("Menu") {
		t.Fatalf("the focus is not back on Menu: open=%v", open.Peek())
	}
}

// Back to a page whose search field a finger tapped before it left for
// another page does not focus the field again.
func TestTouchRouterBackDoesNotFocusTheTextInput(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageNone
	q := NewSignal("")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/"):
				TextInput(q).Label("Search")
				Button("Open").OnClick(func() { r.Push("/note") })
			case rt.Match("/note"):
				Text("A note")
			}
		})
	}, 320, 480)
	defer tt.Close()

	fingerTap(tt, "Search")
	fingerTap(tt, "Open")
	if !tt.HasText("A note") {
		t.Fatal("Open did not push the note")
	}
	r.Back()
	if !tt.HasText("Open") {
		t.Fatal("Back did not return to the list")
	}
	if tt.Focused("Search") || tt.h.input.Active {
		t.Fatalf("Back gave the focus to the search: focused=%v keyboard=%v", tt.Focused("Search"), tt.h.input.Active)
	}
}

// With a mouse, Back returns to the button that opened the page.
func TestMouseRouterBackFocusesWhatOpenedThePage(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageNone
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/"):
				Button("Open").OnClick(func() { r.Push("/note") })
			case rt.Match("/note"):
				Text("A note")
			}
		})
	}, 320, 480)
	defer tt.Close()

	tt.Click("Open")
	r.Back()
	if !tt.Focused("Open") {
		t.Fatal("Back did not return the focus to Open")
	}
}
