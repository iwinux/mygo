//go:build !darwin && !linux && !windows

package native

import "errors"

func (m *Module) open() (library, error) { return nil, errors.ErrUnsupported }

func isMainThread() bool { return false }

func freeBlock(uintptr) {}

// LibraryName is the file of a module's implementation elsewhere.
func LibraryName(module string) string { return "lib" + module + ".so" }

func allocate(n int) uintptr { return 0 }
func deallocate(p uintptr)   {}

func releaseSurface(uintptr) {}
