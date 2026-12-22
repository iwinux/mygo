package main

import (
	"context"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/nativegen"
	"github.com/egoist/mygo/internal/nativelib"
)

// Builds the example Rust module (examples/rust-android/echo) for Android's
// arm64 ABI with the NDK's clang, as `mygo build -platform android` does:
// cargo cross-compiles it, the library goes into jniLibs, and its LOAD
// segments are aligned for 16 KB pages. Skipped where the toolchain is not
// installed.
func TestAndroidRustBuildsExample(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("cargo is not installed")
	}
	libdir, err := exec.Command("rustc", "--print", "target-libdir", "--target", "aarch64-linux-android").Output()
	if err != nil {
		t.Skip("rustc does not know aarch64-linux-android")
	}
	if entries, err := os.ReadDir(strings.TrimSpace(string(libdir))); err != nil || len(entries) == 0 {
		t.Skip("the aarch64-linux-android Rust target is not installed")
	}
	tc, err := newAndroidToolchain()
	if err != nil {
		t.Skip(err)
	}
	c := &Config{root: t.TempDir(), Android: Android{MinSdk: 26}}
	src := filepath.Join(t.TempDir(), "rust")
	if err := copyRustTree(filepath.Join("..", "..", "examples", "rust-android", "echo", "rust"), src); err != nil {
		t.Fatal(err)
	}
	lib := nativelib.Library{Name: "Echo", Build: &nativelib.Build{Cargo: "./rust"}}
	m := &nativegen.Module{Name: "Echo"}
	jniLibs := filepath.Join(t.TempDir(), "jniLibs")
	t.Setenv("MYGO_NATIVE_CACHE", t.TempDir())
	// The debug profile keeps this quick; the release plan, with its strip,
	// is checked by TestAndroidRustBuildPlan, and `mygo build` runs it.
	if err := tc.buildRustModule(context.Background(), c, m, lib, src, "arm64-v8a", jniLibs, filepath.Join(t.TempDir(), "cargo"), true, nil); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(jniLibs, "arm64-v8a", "libEcho.so")
	f, err := elf.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Machine != elf.EM_AARCH64 || f.Type != elf.ET_DYN {
		t.Errorf("%s is %v %v, want a dynamic library for AArch64", filepath.Base(dest), f.Machine, f.Type)
	}
	file, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	align, err := elfLoadAlign(file)
	if err != nil {
		t.Fatal(err)
	}
	if align < androidPageSize {
		t.Errorf("LOAD segments are aligned to %d, not %d", align, androidPageSize)
	}
	found := false
	syms, err := f.DynamicSymbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range syms {
		if s.Name == "mygo_echo_init" {
			found = true
		}
	}
	if !found {
		t.Error("libEcho.so exports no mygo_echo_init")
	}
}
