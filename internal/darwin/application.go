//go:build darwin && !ios

package darwin

import (
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

// registerApplicationClass makes MyGoApplication, the NSApplication that
// keeps input methods from taking a chord's modifier for a tap of it.
//
// NSApplication's sendEvent: hands every flagsChanged event to the input
// method's session itself, whatever the view's input context: an input
// method that toggles on a tap of Shift or Control alone (RIME, Sogou and
// others switch between Chinese and English so) sees the modifier go down
// and up. In a text view it also sees the key typed between and so knows
// the tap from a chord; a key the surface keeps from it (input methods off
// in the text input, or a key the content handled) it never sees, and it
// took Shift+A for a tap of Shift.
//
// So when such a key went down under a Shift or Control, and the modifier
// is let go while an input method could still take it for a tap, the view
// is told of the release at once and the input method only once that time
// has passed (see tapWindow). It is told in the end, or it would go on
// thinking the modifier held, and the next real tap would only undo that.
// A modifier pressed and let go alone reaches it as ever.
func registerApplicationClass() {
	classDef("MyGoApplication", "NSApplication", nil, []objc.MethodDef{
		method("sendEvent:", func(self id, cmd objc.SEL, ev id) {
			if b := theBackend; b != nil && send(ev, "type") == nsEventTypeFlagsChanged {
				if s := b.chordRelease(ev); s != nil {
					send(s.view, "flagsChanged:", uintptr(ev))
					s.holdRelease(ev)
					return
				}
				// A later modifier event stands for the one held back too: an
				// input method reads what changed from the flags it is given.
				if w := b.byNSWindow[send(ev, "window")]; w != nil && w.surface != nil {
					w.surface.dropHeldRelease()
				}
			}
			sendSuper(self, "MyGoApplication", cmd, uintptr(ev))
		}),
	})
}

const nsEventTypeFlagsChanged = 12

// tapWindow is how long after a modifier went down an input method may
// still take its release for a tap: RIME's is half a second.
const tapWindow = 600 * time.Millisecond

// chordRelease returns the surface that has the keyboard, if ev lets go of
// a Shift or Control, within tapWindow of its going down, that a key the
// input method was not shown went down under.
func (b *Backend) chordRelease(ev id) *surface {
	w := b.byNSWindow[send(ev, "window")]
	if w == nil || w.surface == nil {
		return nil
	}
	s := w.surface
	if !s.unseenKey || !s.isFocused() || time.Since(s.modifierDown) >= tapWindow {
		return nil
	}
	code, down := platform.MacFlagsChanged(uint16(send(ev, "keyCode")), uint(send(ev, "modifierFlags")))
	if down {
		return nil
	}
	switch code {
	case platform.CodeShiftLeft, platform.CodeShiftRight, platform.CodeControlLeft, platform.CodeControlRight:
		return s
	}
	return nil
}

// isFocused reports whether the surface's view has the keyboard: first
// responder of the key window.
func (s *surface) isFocused() bool {
	return s.w != nil && !s.w.closed && s.w.win != 0 && s.view != 0 &&
		sendBool(s.w.win, "isKeyWindow") && send(s.w.win, "firstResponder") == s.view
}

// holdRelease keeps ev, a modifier's release the view has been told of,
// from the input method until tapWindow has passed since the modifier went
// down.
func (s *surface) holdRelease(ev id) {
	s.dropHeldRelease()
	s.heldRelease = retain(ev)
	seq := s.heldSeq
	afterTapWindow(tapWindow-time.Since(s.modifierDown), func() {
		s.w.b.post(func() { s.sendHeldRelease(seq) })
	})
}

// afterTapWindow runs fn, on any goroutine, once d has passed. The tests,
// which have no main queue for it to post to, give the release themselves.
var afterTapWindow = func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }

// sendHeldRelease gives the input method the seq-th release held back,
// through NSApplication's own dispatch, unless a later modifier event took
// its place. The view, which AppKit tells of it again, has heard of it.
func (s *surface) sendHeldRelease(seq int) {
	if s.heldRelease == 0 || s.heldSeq != seq {
		return
	}
	held := s.heldRelease
	s.heldRelease = 0
	if !s.w.closed {
		s.toldRelease = held
		sendSuper(s.w.b.app, "MyGoApplication", sel("sendEvent:"), uintptr(held))
		s.toldRelease = 0
	}
	release(held)
}

// dropHeldRelease forgets the release held back, and the timer's turn to
// give it.
func (s *surface) dropHeldRelease() {
	s.heldSeq++
	if s.heldRelease != 0 {
		release(s.heldRelease)
		s.heldRelease = 0
	}
}
