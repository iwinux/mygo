//go:build darwin && !ios

package darwin

import (
	"os"
	"runtime"
	"sync"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
)

func init() {
	// Keep TestMain on OS thread 0 so AppKit calls that want the main thread
	// (NSApplication's sendEvent:, a view's key events) can run via
	// runOnMainTest.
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

type stubFocusWindow struct {
	obj            id
	key            bool
	firstResponder id
}

var (
	stubFocusWinOnce sync.Once
	stubFocusWins    = map[id]*stubFocusWindow{}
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

// focusedSurfaceFixture makes a surface with a real MyGoSurfaceView that has
// the keyboard in a window standing for a key one.
func focusedSurfaceFixture(t *testing.T) (*surface, *stubFocusWindow) {
	t.Helper()
	var (
		s    *surface
		fw   *stubFocusWindow
		prev *Backend
	)
	runOnMainTest(t, func() error {
		load()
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
