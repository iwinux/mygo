//go:build android

package ffi

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Android keeps an app's native libraries in its APK, uncompressed and
// aligned, unless android.extractNativeLibs has the installer extract
// them. A library there is loaded with android_dlopen_ext from a file
// descriptor of the APK and the offset of its bytes (android_dlextinfo's
// ANDROID_DLEXT_USE_LIBRARY_FD and ANDROID_DLEXT_USE_LIBRARY_FD_OFFSET),
// as Android's own System.loadLibrary does. The Kotlin host names the
// APK in MYGO_APK before Go starts.

// androidABI returns the ABI directory of the APK for GOARCH, or "".
func androidABI(goarch string) string {
	switch goarch {
	case "arm64":
		return "arm64-v8a"
	case "arm":
		return "armeabi-v7a"
	case "amd64":
		return "x86_64"
	case "386":
		return "x86"
	}
	return ""
}

// androidDlextInfo is C's android_dlextinfo (android/dlext.h).
type androidDlextInfo struct {
	Flags            uint64
	ReservedAddr     uintptr
	ReservedSize     uintptr
	RelroFD          int32
	LibraryFD        int32
	LibraryFDOffset  int64
	LibraryNamespace uintptr
}

const (
	androidDlextUseLibraryFD       = 0x10
	androidDlextUseLibraryFDOffset = 0x20
)

var androidLibc struct {
	once      sync.Once
	dlopenExt uintptr
	dlerror   uintptr
	err       error
}

// androidFunctions returns android_dlopen_ext and dlerror from libc.so.
func androidFunctions() (dlopenExt, dlerror uintptr, err error) {
	androidLibc.once.Do(func() {
		h, err := open("libc.so")
		if err != nil {
			androidLibc.err = err
			return
		}
		if androidLibc.dlopenExt, err = symbol(h, "android_dlopen_ext"); err != nil {
			androidLibc.err = err
			return
		}
		androidLibc.dlerror, _ = symbol(h, "dlerror")
	})
	return androidLibc.dlopenExt, androidLibc.dlerror, androidLibc.err
}

// openFromAPK loads lib<name>.so from the APK that MYGO_APK names, for
// runtime.GOARCH's ABI, and returns its handle.
func openFromAPK(fileName string) (uintptr, error) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return 0, fmt.Errorf("loading %s from the APK: only 64-bit ABIs", fileName)
	}
	apk := os.Getenv("MYGO_APK")
	if apk == "" {
		return 0, errors.New("MYGO_APK is not set")
	}
	abi := androidABI(runtime.GOARCH)
	if abi == "" {
		return 0, fmt.Errorf("no Android ABI for %s", runtime.GOARCH)
	}
	entry := "lib/" + abi + "/" + fileName
	z, err := zip.OpenReader(apk)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	var f *zip.File
	for _, e := range z.File {
		if e.Name == entry {
			f = e
			break
		}
	}
	if f == nil {
		return 0, fmt.Errorf("%s has no %s", apk, entry)
	}
	if f.Method != zip.Store {
		return 0, fmt.Errorf("%s in %s is compressed, not stored: it cannot be loaded from there", entry, apk)
	}
	off, err := f.DataOffset()
	if err != nil {
		return 0, fmt.Errorf("%s in %s: %w", entry, apk, err)
	}
	dlopenExt, dlerror, err := androidFunctions()
	if err != nil {
		return 0, err
	}
	af, err := os.Open(apk)
	if err != nil {
		return 0, err
	}
	defer af.Close()
	name := append([]byte(apk+"!/"+entry), 0)
	info := androidDlextInfo{
		Flags:           androidDlextUseLibraryFD | androidDlextUseLibraryFDOffset,
		LibraryFD:       int32(af.Fd()),
		LibraryFDOffset: off,
	}
	h, _, _ := purego.SyscallN(dlopenExt,
		uintptr(unsafe.Pointer(&name[0])),
		uintptr(purego.RTLD_NOW|purego.RTLD_LOCAL),
		uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(name)
	runtime.KeepAlive(&info)
	runtime.KeepAlive(af)
	if h == 0 {
		msg := "android_dlopen_ext failed"
		if dlerror != 0 {
			if p, _, _ := purego.SyscallN(dlerror); p != 0 {
				msg = GoString(*(*unsafe.Pointer)(unsafe.Pointer(&p)))
			}
		}
		return 0, fmt.Errorf("%s in %s: %s", entry, apk, strings.TrimSpace(msg))
	}
	return h, nil
}
