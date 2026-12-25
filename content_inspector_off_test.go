//go:build mygo_noinspector && !js

package mygo

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowDevToolsNoInspector verifies Window's DevTools methods do
// nothing when the inspector is compiled out with mygo_noinspector.
func TestContentWindowDevToolsNoInspector(t *testing.T) {
	var box ui.Element
	view := func() {
		ui.Box().Ref(&box).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
	width := func() (w float32) {
		onMain(func() { w = box.Bounds().W })
		return w
	}

	w, fw, s := contentWindow(t, view)
	w.OpenDevTools()
	frame(s)
	if w.IsDevToolsOpened() || fw.IsDevToolsOpened() || width() != 300 {
		t.Errorf("with mygo_noinspector, OpenDevTools changed state: opened=%v web=%v width=%v", w.IsDevToolsOpened(), fw.IsDevToolsOpened(), width())
	}
	w.ToggleDevTools()
	frame(s)
	if w.IsDevToolsOpened() || width() != 300 {
		t.Errorf("with mygo_noinspector, ToggleDevTools changed state: opened=%v width=%v", w.IsDevToolsOpened(), width())
	}
	w.CloseDevTools()
	frame(s)
	if w.IsDevToolsOpened() || width() != 300 {
		t.Errorf("with mygo_noinspector, CloseDevTools changed state: opened=%v width=%v", w.IsDevToolsOpened(), width())
	}
}
