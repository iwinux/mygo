//go:build android

package native

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"

	"github.com/egoist/mygo/internal/nativehost"
)

// On Android a module's implementation is Kotlin, which Go calls through
// JNI (nativehost.Kotlin, which the host's Go side sets), or Rust, a
// native library which Go calls through purego as it does on desktops.
// The CLI builds one implementation per module on Android: Kotlin when it
// has it, else Rust (moduleLang). Both can be in one app, and the
// generated Go names the languages the module has, which choose here.

func (m *Module) open() (library, error) {
	switch androidLanguage(m.Langs, runtime.GOARCH) {
	case "kotlin":
		return m.openKotlin()
	case "rust":
		return m.openFFI()
	}
	return nil, errors.ErrUnsupported
}

func init() {
	nativehost.Handle = func(kind, id uint64, status int64, data []byte) (int64, []byte, bool) {
		st, out, ok := handle(kind, id, status, data)
		if !ok {
			return 0, nil, false
		}
		b := append([]byte(nil), out.bytes()...)
		out.release()
		return st, b, true
	}
}

// openKotlin initializes the module's Kotlin, whose generated object the
// host loads by its class's name (m.Kotlin). Kotlin tells Go what happens
// later through nativehost.Handle, as purego's callback does on desktops.
func (m *Module) openKotlin() (library, error) {
	k := nativehost.Kotlin
	if k == nil {
		return nil, errors.New("native: the app's host has no native modules: build it with mygo build -platform android")
	}
	for _, name := range m.Deps {
		dep := registered(name)
		if dep == nil {
			return nil, fmt.Errorf("native: %s uses the native module %s, which the program does not link", m.Name, name)
		}
		if _, err := dep.load(); err != nil {
			return nil, err
		}
	}
	idx := lastModule.Add(1)
	modules.Store(idx, m)
	if msg := k.Init(m.Name, m.Kotlin, idx<<contBits); msg != "" {
		modules.Delete(idx)
		return nil, fmt.Errorf("native: %s", msg)
	}
	return &kotlinLibrary{name: m.Name}, nil
}

// kotlinLibrary is a module implemented in Kotlin, by the name it
// registered under in nativehost.Kotlin.
type kotlinLibrary struct{ name string }

func (l *kotlinLibrary) invoke(m *Module, name string, h uint64, args []byte, call uint64) reply {
	b := nativehost.Kotlin.Invoke(l.name, name, h, args, call)
	if len(b) < 8 {
		return reply{status: statusOK}
	}
	return reply{status: int64(binary.LittleEndian.Uint64(b)), data: b[8:]}
}

// directSym calls a method of numbers by its name.
func (l *kotlinLibrary) directSym(m *Module, name string, h uint64, args []uintptr) uintptr {
	a := make([]uint64, len(args))
	for i, v := range args {
		a[i] = uint64(v)
	}
	return uintptr(nativehost.Kotlin.Direct(l.name, name, h, a))
}

func (l *kotlinLibrary) release(m *Module, h uint64) {
	nativehost.Kotlin.Op(l.name, "release", h, 0, nil)
}
func (l *kotlinLibrary) cancel(m *Module, call uint64) {
	nativehost.Kotlin.Op(l.name, "cancel", call, 0, nil)
}
func (l *kotlinLibrary) next(m *Module, call uint64) {
	nativehost.Kotlin.Op(l.name, "next", call, 0, nil)
}
func (l *kotlinLibrary) resume(m *Module, cont uint64, status int64, data []byte) {
	nativehost.Kotlin.Op(l.name, "resume", cont, status, data)
}

// releaseSurface has no surfaces to release: Kotlin implementations take
// no textures.
func releaseSurface(uintptr) {}
