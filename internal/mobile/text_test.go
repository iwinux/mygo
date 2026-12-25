package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
)

// glueHost is the host's glue as start finds it, before the app made its
// backend: it answers calls on the caller's thread.
type glueHost struct{ fonts []string }

func (h *glueHost) call([]byte) []byte { return nil }
func (h *glueHost) post()              {}
func (h *glueHost) callHere(msg []byte) []byte {
	r := wire.Reader{Buf: msg}
	switch r.Uvarint() {
	case wire.CallRegisterFont:
		r.Bytes()
		family := r.String()
		h.fonts = append(h.fonts, family)
		var w wire.Writer
		w.String(family)
		w.String("")
		return w.Buf
	case wire.CallCheckFontFamilies:
		names := r.Strings()
		var resolved []string
		var mono []bool
		for _, n := range names {
			if n == "missing" {
				continue
			}
			resolved = append(resolved, n)
			mono = append(mono, n == "monospace" || n == "serif-monospace")
		}
		var w wire.Writer
		w.Strings(resolved)
		w.Bools(mono)
		return w.Buf
	default:
		return nil
	}
}

// A font registered before App.Run, as an app's main does first, reaches
// the host: the backend comes only with App.Run.
func TestRegisterFontBeforeBackend(t *testing.T) {
	old := current.Swap(nil)
	t.Cleanup(func() { current.Store(old) })
	h := &glueHost{}
	theHost = h
	t.Cleanup(func() { theHost = nil })
	family, err := RegisterFont([]byte("font"), "Brand")
	if err != nil || family != "Brand" {
		t.Fatalf("RegisterFont = %q, %v", family, err)
	}
	if len(h.fonts) != 1 {
		t.Fatalf("the host got %q", h.fonts)
	}
}

// A font registered before the glue started Go with its host, as an app's
// init functions do, waits for the host.
func TestRegisterFontBeforeHost(t *testing.T) {
	old := current.Swap(nil)
	t.Cleanup(func() { current.Store(old) })
	theHost = nil
	t.Cleanup(func() { theHost = nil; earlyFonts.fonts = nil })
	family, err := RegisterFont([]byte("font"), "Brand")
	if err != nil || family != "Brand" {
		t.Fatalf("RegisterFont = %q, %v", family, err)
	}
	if _, err := RegisterFont([]byte("font"), ""); err == nil {
		t.Fatal("a font with no family registered before the host")
	}
	h := &glueHost{}
	theHost = h
	registerEarlyFonts(h)
	if len(h.fonts) != 1 || h.fonts[0] != "Brand" {
		t.Fatalf("the host got %q", h.fonts)
	}
}

func TestCheckFontFamilies(t *testing.T) {
	old := current.Swap(nil)
	t.Cleanup(func() { current.Store(old) })
	h := &glueHost{}
	theHost = h
	t.Cleanup(func() { theHost = nil })
	names, mono, ok := CheckFontFamilies([]string{"sans-serif", "missing", "monospace", "serif-monospace"})
	if !ok {
		t.Fatal("CheckFontFamilies returned ok=false")
	}
	if !slices.Equal(names, []string{"sans-serif", "monospace", "serif-monospace"}) {
		t.Errorf("names = %v", names)
	}
	if !slices.Equal(mono, []bool{false, true, true}) {
		t.Errorf("monospaced = %v", mono)
	}
}
