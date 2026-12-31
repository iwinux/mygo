//go:build darwin && !ios

package darwin

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

// The release of a Shift that a key went down under is held back from
// input methods when they were not shown that key and could still take the
// Shift for a tap, and not otherwise: a tap of Shift alone, a chord whose
// key they were shown, or one held past the tap's time reaches them as ever.
func TestChordModifierReleaseIsHeldBackFromInputMethodsThatMissedItsKey(t *testing.T) {
	s, _ := focusedSurfaceFixture(t)
	runOnMainTest(t, func() error {
		var err error
		shown := 0
		interpret, after := interpretKeys, afterTapWindow
		interpretKeys = func(view, ev id) { shown++ }
		afterTapWindow = func(time.Duration, func()) {}
		defer func() { interpretKeys, afterTapWindow = interpret, after }()
		withPool(func() {
			const shift, leftShift = 1 << 17, 0x0002
			key := sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:")
			event := func(typ uint, flags uint, code uint16, chars string) id {
				return msgKeyEvent(class("NSEvent"), key, typ, NSPoint{}, flags, 0, 0, 0, nsString(chars), nsString(chars), false, code)
			}
			shiftDown := func() { send(s.view, "flagsChanged:", uintptr(event(12, shift|leftShift, 56, ""))) }
			keyA := func() { send(s.view, "keyDown:", uintptr(event(10, shift|leftShift, 0, "A"))) }
			shiftUp := event(12, 0, 56, "")
			// The events have no window: the fixture's stands for it.
			s.w.b.byNSWindow = map[id]*window{0: s.w}
			kept := func() bool { return theBackend.chordRelease(shiftUp) == s }

			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: true})
			shiftDown()
			if kept() {
				err = fmt.Errorf("a Shift let go alone was kept from input methods")
				return
			}
			shiftDown()
			keyA()
			if shown != 0 || !kept() {
				err = fmt.Errorf("Shift+A with input methods off: shown the key %d times, release kept = %t, want 0 and true", shown, kept())
				return
			}
			// The input may turn input methods on under the chord, as Vim's A does.
			s.SetTextInput(platform.TextInputState{Active: true})
			if !kept() {
				err = fmt.Errorf("the release was not kept once the chord's key turned input methods on")
				return
			}
			shiftDown()
			if kept() {
				err = fmt.Errorf("the next Shift, let go alone, was kept from input methods")
				return
			}
			keyA()
			if shown != 1 || kept() {
				err = fmt.Errorf("Shift+A with input methods on: shown the key %d times, release kept = %t, want 1 and false", shown, kept())
				return
			}
			if theBackend.chordRelease(event(12, shift|leftShift, 56, "")) != nil {
				err = fmt.Errorf("a Shift going down was kept from input methods")
				return
			}

			// A chord held past the time a tap takes needs nothing held back.
			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: true})
			shiftDown()
			keyA()
			s.modifierDown = time.Now().Add(-tapWindow)
			if kept() {
				err = fmt.Errorf("the release of a Shift held past the tap window was kept from input methods")
				return
			}

			// What is held back is given once, by the timer whose turn it is and
			// no earlier one, and the view is not told of it twice.
			if objc.GetClass("MyGoApplication") == 0 {
				registerApplicationClass()
			}
			s.w.b.app = send(class("NSApplication"), "sharedApplication")
			s.modifierDown = time.Now()
			s.holdRelease(shiftUp)
			stale := s.heldSeq
			s.dropHeldRelease()
			if s.heldRelease != 0 {
				err = fmt.Errorf("a later modifier event left the release held back")
				return
			}
			s.holdRelease(shiftUp)
			s.sendHeldRelease(stale)
			if s.heldRelease == 0 {
				err = fmt.Errorf("the timer of a release that was dropped gave the next one")
				return
			}
			s.sendHeldRelease(s.heldSeq)
			if s.heldRelease != 0 {
				err = fmt.Errorf("the release held back was not given")
				return
			}
			told := 0
			s.w.h = countingWindowHandler{n: &told}
			s.toldRelease = shiftUp
			send(s.view, "flagsChanged:", uintptr(shiftUp))
			s.toldRelease = 0
			if told != 0 {
				err = fmt.Errorf("the view passed on %d events for the release being given to the input method, want none", told)
				return
			}
			send(s.view, "flagsChanged:", uintptr(shiftUp))
			if told == 0 {
				err = fmt.Errorf("the view passed on nothing for a release it was told of itself")
			}
		})
		return err
	})
}

type countingWindowHandler struct {
	platform.WindowHandler
	n *int
}

func (h countingWindowHandler) SurfaceEvent(platform.SurfaceEvent) bool {
	*h.n++
	return false
}
