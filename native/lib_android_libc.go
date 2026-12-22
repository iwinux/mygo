//go:build android

package native

import "github.com/ebitengine/purego"

// openLibc returns bionic libc's malloc and free, with which Go and the
// implementations allocate the blocks they give each other. Android's C
// library is libc.so; the main-thread check is not used here (see
// mainThread).
func openLibc() (malloc, free, isMain uintptr, err error) {
	h, err := purego.Dlopen("libc.so", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return 0, 0, 0, err
	}
	for name, p := range map[string]*uintptr{"malloc": &malloc, "free": &free} {
		if *p, err = purego.Dlsym(h, name); err != nil {
			return 0, 0, 0, err
		}
	}
	return malloc, free, 0, nil
}

// mainThread reports false: on Android Go's main thread is not the UI
// thread, which main-thread methods hop to through nativehost.OnUI.
func mainThread() bool { return false }

// olderMacOS is false off macOS: a module's minimum is macOS's.
func olderMacOS(string) bool { return false }
