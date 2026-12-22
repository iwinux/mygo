//go:build !android

package ffi

import "errors"

// openFromAPK is Android's: libraries elsewhere are files.
func openFromAPK(string) (uintptr, error) { return 0, errors.ErrUnsupported }
