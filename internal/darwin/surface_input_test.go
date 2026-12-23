//go:build darwin && !ios

package darwin

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
)

func init() {
	// Keep TestMain on OS thread 0 so AppKit/TSM calls that assert the main
	// thread (e.g. -[NSTextInputContext activate]) can run via runOnMainTest.
	runtime.LockOSThread()
}

var testMainQueue = make(chan func())

func TestMain(m *testing.M) {
	done := make(chan int, 1)
	go func() {
		done <- m.Run()
	}()
	for {
		select {
		case fn := <-testMainQueue:
			fn()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func runOnMainTest(t *testing.T, fn func() error) {
	t.Helper()
	var (
		err      error
		panicked any
	)
	done := make(chan struct{})
	testMainQueue <- func() {
		defer func() {
			panicked = recover()
			close(done)
		}()
		err = fn()
	}
	<-done
	if panicked != nil {
		panic(panicked)
	}
	if err != nil {
		t.Fatal(err)
	}
}

type stubTextClient struct {
	sel      platform.TextSelection
	inserted []string
}

func (c *stubTextClient) TextForRange(r platform.TextRange) (string, platform.TextRange) {
	return "", r
}
func (c *stubTextClient) Selection() platform.TextSelection       { return c.sel }
func (c *stubTextClient) MarkedRange() (platform.TextRange, bool) { return platform.TextRange{}, false }
func (c *stubTextClient) ReplaceText(_ *platform.TextRange, s string) {
	c.inserted = append(c.inserted, s)
}
func (c *stubTextClient) SetMarkedText(_ *platform.TextRange, _ string, _ platform.TextRange) {
}
func (c *stubTextClient) UnmarkText() {}
func (c *stubTextClient) BoundsForRange(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	return platform.RectF{X: 10, Y: 20, W: 1, H: 16}, r, true
}
func (c *stubTextClient) IndexForPoint(_, _ float64) (int, bool) { return 0, false }

func TestSurfaceInsertTextWhileBlurred(t *testing.T) {
	client := &stubTextClient{sel: platform.TextSelection{Range: platform.TextRange{Start: 3, End: 5}}}
	s := &surface{
		blurred: platform.TextInputState{Active: true, Client: client},
	}

	if got := s.selectedRange(); got != (nsRange{Location: 3, Length: 2}) {
		t.Fatalf("selectedRange while blurred = %+v, want {3 2}", got)
	}

	s.insertText("😀", nsRange{Location: nsNotFound})
	if len(client.inserted) != 1 || client.inserted[0] != "😀" {
		t.Fatalf("insertText while blurred delivered %q, want [😀]", client.inserted)
	}

	// Clearing blurred (e.g. on resignFirstResponder) disables fallback.
	s.blurred = platform.TextInputState{}
	if got := s.selectedRange(); got.Location != nsNotFound {
		t.Fatalf("selectedRange after clearing blurred = %+v, want nsNotFound", got)
	}
}

type stubFocusWindow struct {
	obj            id
	key            bool
	firstResponder id
}

var (
	stubFocusWinOnce sync.Once
	stubFocusWins    = map[id]*stubFocusWindow{}

	tsmTestOnce          sync.Once
	tsmGetActiveDocument func() uintptr
)

func newStubFocusWindow() *stubFocusWindow {
	load()
	stubFocusWinOnce.Do(func() {
		classDef("MyGoTestFocusWindow", "NSObject", nil, []objc.MethodDef{
			method("isKeyWindow", func(self id, _ objc.SEL) bool {
				if fw := stubFocusWins[self]; fw != nil {
					return fw.key
				}
				return false
			}),
			method("firstResponder", func(self id, _ objc.SEL) id {
				if fw := stubFocusWins[self]; fw != nil {
					return fw.firstResponder
				}
				return 0
			}),
		})
	})
	fw := &stubFocusWindow{obj: alloc("MyGoTestFocusWindow")}
	stubFocusWins[fw.obj] = fw
	return fw
}

func (fw *stubFocusWindow) close() {
	delete(stubFocusWins, fw.obj)
	release(fw.obj)
	fw.obj = 0
}

type noopWindowHandler struct {
	platform.WindowHandler
}

func (noopWindowHandler) SurfaceEvent(platform.SurfaceEvent) bool { return false }

func inputContextFixture(t *testing.T) (*surface, *stubFocusWindow) {
	t.Helper()
	var (
		s    *surface
		fw   *stubFocusWindow
		prev *Backend
	)
	runOnMainTest(t, func() error {
		load()
		tsmTestOnce.Do(func() {
			purego.RegisterLibFunc(&tsmGetActiveDocument, libCarbon, "TSMGetActiveDocument")
		})
		withPool(func() { send(class("NSApplication"), "sharedApplication") })
		if objc.GetClass("MyGoSurfaceView") == 0 {
			registerSurfaceClass()
		}
		b := &Backend{bySurface: map[id]*surface{}}
		fw = newStubFocusWindow()
		w := &window{b: b, win: fw.obj, h: noopWindowHandler{}}
		var view id
		withPool(func() {
			view = msgInitRect(send(class("MyGoSurfaceView"), "alloc"), sel("initWithFrame:"), NSRect{})
		})
		s = &surface{w: w, view: view}
		w.surface = s
		b.bySurface[view] = s
		fw.key = true
		fw.firstResponder = view
		prev = theBackend
		theBackend = b
		return nil
	})
	t.Cleanup(func() {
		runOnMainTest(t, func() error {
			withPool(func() {
				s.deactivateInputContext()
				s.w.closed = true
				delete(s.w.b.bySurface, s.view)
				release(s.view)
				fw.close()
			})
			theBackend = prev
			return nil
		})
	})
	return s, fw
}

// TestSurfaceInputContextNoInputMethod verifies that MyGoSurfaceView returns
// no NSTextInputContext (and deactivates its active TSM document) whenever no
// text input is focused or NoInputMethod is set, and restores and reactivates
// it once NoInputMethod clears.
func TestSurfaceInputContextNoInputMethod(t *testing.T) {
	s, fw := inputContextFixture(t)
	runOnMainTest(t, func() error {
		var err error
		withPool(func() {
			// Initially no text input is active: inputContext is nil and no TSM
			// document is active.
			if got := send(s.view, "inputContext"); got != 0 {
				err = fmt.Errorf("initial inputContext = %v, want 0", got)
				return
			}
			if s.inputCtx != 0 {
				err = fmt.Errorf("initial inputCtx = %v, want 0", s.inputCtx)
				return
			}
			if got := tsmGetActiveDocument(); got != 0 {
				err = fmt.Errorf("initial TSMGetActiveDocument = %#x, want 0", got)
				return
			}

			// Focusing an editor with NoInputMethod (e.g. Vim normal mode) keeps
			// inputContext nil and does not activate a TSM document.
			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: true})
			if got := send(s.view, "inputContext"); got != 0 {
				err = fmt.Errorf("NoInputMethod inputContext = %v, want 0", got)
				return
			}
			if got := tsmGetActiveDocument(); got != 0 {
				err = fmt.Errorf("NoInputMethod TSMGetActiveDocument = %#x, want 0", got)
				return
			}

			// Turning NoInputMethod off (e.g. Vim insert mode) exposes the view's
			// NSTextInputContext and activates its TSM document.
			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: false})
			ctx := send(s.view, "inputContext")
			if ctx == 0 {
				err = fmt.Errorf("insert mode inputContext = 0, want non-nil")
				return
			}
			if s.inputCtx != ctx {
				err = fmt.Errorf("cached inputCtx = %v, want %v", s.inputCtx, ctx)
				return
			}
			if got := tsmGetActiveDocument(); got == 0 {
				err = fmt.Errorf("insert mode TSMGetActiveDocument = 0, want active TSM document")
				return
			}

			// Turning NoInputMethod back on discards any composition, returns nil,
			// and deactivates the previously active NSTextInputContext so
			// modifier-only flagsChanged events do not reach the input method.
			s.marked = "ni"
			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: true})
			if s.marked != "" {
				err = fmt.Errorf("after NoInputMethod on: marked = %q, want empty", s.marked)
				return
			}
			if got := send(s.view, "inputContext"); got != 0 {
				err = fmt.Errorf("after NoInputMethod on: inputContext = %v, want 0", got)
				return
			}
			if got := tsmGetActiveDocument(); got != 0 {
				err = fmt.Errorf("after NoInputMethod on: TSMGetActiveDocument = %#x, want 0", got)
				return
			}

			// Returning to insert mode restores the same NSTextInputContext and
			// reactivates it.
			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: false})
			if got := send(s.view, "inputContext"); got != ctx {
				err = fmt.Errorf("after NoInputMethod off: inputContext = %v, want %v", got, ctx)
				return
			}
			if got := tsmGetActiveDocument(); got == 0 {
				err = fmt.Errorf("after NoInputMethod off: TSMGetActiveDocument = 0, want active")
				return
			}

			// Blurring the text input clears inputContext and deactivates TSM.
			s.SetTextInput(platform.TextInputState{Active: false})
			if got := send(s.view, "inputContext"); got != 0 {
				err = fmt.Errorf("inactive inputContext = %v, want 0", got)
				return
			}
			if got := tsmGetActiveDocument(); got != 0 {
				err = fmt.Errorf("inactive TSMGetActiveDocument = %#x, want 0", got)
				return
			}

			// While the window is not key, enabling IME exposes inputContext for
			// AppKit but must not steal TSM activation.
			fw.key = false
			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: false})
			if got := send(s.view, "inputContext"); got != ctx {
				err = fmt.Errorf("non-key inputContext = %v, want %v", got, ctx)
				return
			}
			if got := tsmGetActiveDocument(); got != 0 {
				err = fmt.Errorf("non-key TSMGetActiveDocument = %#x, want 0", got)
				return
			}

			// Blurred fallback (e.g. Character Viewer) keeps inputContext only
			// when the blurred input allowed input methods, and becoming key
			// without a focused input deactivates any context AppKit activated.
			s.SetTextInput(platform.TextInputState{Active: false})
			s.blurred = platform.TextInputState{Active: true, NoInputMethod: true}
			if got := send(s.view, "inputContext"); got != 0 {
				err = fmt.Errorf("blurred NoInputMethod inputContext = %v, want 0", got)
				return
			}
			s.blurred = platform.TextInputState{Active: true, NoInputMethod: false}
			if got := send(s.view, "inputContext"); got != ctx {
				err = fmt.Errorf("blurred IME inputContext = %v, want %v", got, ctx)
				return
			}
			// Simulate AppKit activating inputContext during becomeKeyWindow, then
			// surfaceKeyChanged(true) clearing blurred with no active input.
			fw.key = true
			send(ctx, "activate")
			s.w.surfaceKeyChanged(true)
			if got := send(s.view, "inputContext"); got != 0 {
				err = fmt.Errorf("after key regain with no input: inputContext = %v, want 0", got)
				return
			}
			if got := tsmGetActiveDocument(); got != 0 {
				err = fmt.Errorf("after key regain with no input: TSMGetActiveDocument = %#x, want 0", got)
				return
			}
		})
		return err
	})
}

// TestSurfaceInputContextASCIICleanup verifies that leaving an ASCII text
// input for NoInputMethod (or no input) clears allowedInputSourceLocales on
// the underlying NSTextInputContext before deactivating it, and that nil-view
// surfaces handle SetTextInput and discardComposition without panicking.
func TestSurfaceInputContextASCIICleanup(t *testing.T) {
	s, fw := inputContextFixture(t)
	runOnMainTest(t, func() error {
		fw.key = false // avoid activating TSM while touching allowedInputSourceLocales
		var err error
		withPool(func() {
			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: false})
			ctx := send(s.view, "inputContext")
			if ctx == 0 {
				err = fmt.Errorf("inputContext = 0, want non-nil")
				return
			}
			roman := appKitString("NSAllRomanInputSourcesLocaleIdentifier")
			locales := send(class("NSArray"), "arrayWithObject:", uintptr(roman))
			send(ctx, "setAllowedInputSourceLocales:", uintptr(locales))
			s.asciiInput = true // leave asciiSource=0 so test does not touch host TIS selection

			s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: true})
			if s.asciiInput {
				err = fmt.Errorf("asciiInput remained true after switching to NoInputMethod")
				return
			}
			if got := send(ctx, "allowedInputSourceLocales"); got != 0 {
				err = fmt.Errorf("allowedInputSourceLocales = %v, want 0 after leaving ASCII input", got)
				return
			}
		})
		return err
	})

	// Nil-view surface must safely no-op across all inputContext paths.
	nilView := &surface{w: &window{}}
	nilView.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: false})
	nilView.discardComposition()
	nilView.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: true})
	nilView.SetTextInput(platform.TextInputState{Active: false})
}
