//go:build (darwin || linux || windows) && !android

package native

// open loads the module's implementation as a native library.
func (m *Module) open() (library, error) { return m.openFFI() }
