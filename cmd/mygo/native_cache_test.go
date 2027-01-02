package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/nativelib"
)

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A build in the cache is found by its key from any checkout, until a
// package it uses by path changes.
func TestNativeCache(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("MYGO_NATIVE_CACHE", cache)
	work := t.TempDir()
	src := filepath.Join(work, "a", "swift")
	dep := filepath.Join(work, "b")
	writeTestFile(t, filepath.Join(src, "Package.swift"), "a")
	writeTestFile(t, filepath.Join(dep, "Sources", "B.swift"), "b")
	built := filepath.Join(t.TempDir(), "libA.dylib")
	writeTestFile(t, built, "the library")

	key := nativeCacheKey("swift A darwin arm64 debug", "hash", "toolchain")
	if _, _, ok := lookupNativeCache(key, src); ok {
		t.Fatal("found a build in an empty cache")
	}
	files, _, err := storeNativeCache(key, src, nativeCacheEntry{Group: "g", Lib: "libA.dylib"}, []string{built}, []string{dep})
	if err != nil || files == "" {
		t.Fatalf("store: %q, %v", files, err)
	}
	if data, _ := os.ReadFile(filepath.Join(files, "libA.dylib")); string(data) != "the library" {
		t.Fatalf("the kept library: %q", data)
	}

	// Another checkout of the same sources, with its own b beside it.
	other := t.TempDir()
	otherSrc := filepath.Join(other, "a", "swift")
	writeTestFile(t, filepath.Join(otherSrc, "Package.swift"), "a")
	writeTestFile(t, filepath.Join(other, "b", "Sources", "B.swift"), "b")
	for _, s := range []string{src, otherSrc} {
		got, e, ok := lookupNativeCache(key, s)
		if !ok || got != files || e.Lib != "libA.dylib" {
			t.Fatalf("lookup from %s: %q, %+v, %v", s, got, e, ok)
		}
	}
	// The package it uses changed there: the build is not that one's.
	writeTestFile(t, filepath.Join(other, "b", "Sources", "B.swift"), "b changed")
	if _, _, ok := lookupNativeCache(key, otherSrc); ok {
		t.Fatal("a build was found though a package it uses changed")
	}
	if _, _, ok := lookupNativeCache(key, src); !ok {
		t.Fatal("the unchanged checkout lost the build")
	}
	// Built there again, it replaces the entry.
	if _, _, err := storeNativeCache(key, otherSrc, nativeCacheEntry{Group: "g", Lib: "libA.dylib"}, []string{built}, []string{filepath.Join(other, "b")}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := lookupNativeCache(key, otherSrc); !ok {
		t.Fatal("the new build was not kept")
	}
	if _, _, ok := lookupNativeCache(key, src); ok {
		t.Fatal("the old build is still found")
	}

	t.Setenv("MYGO_NATIVE_CACHE", "off")
	if _, _, ok := lookupNativeCache(key, otherSrc); ok {
		t.Fatal("MYGO_NATIVE_CACHE=off found a build")
	}
	if files, stamp, err := storeNativeCache(key, otherSrc, nativeCacheEntry{Group: "g", Lib: "libA.dylib"}, []string{built}, nil); err != nil || files != "" || stamp != "" {
		t.Fatalf("MYGO_NATIVE_CACHE=off kept a build: %q, %q, %v", files, stamp, err)
	}
}

// A build taken from the cache replaces the library already in the
// module when external path-dependency inputs changed since that library
// was installed, even though the cache key (own sources + toolchain) is
// the same.
func TestNativeCacheStaleInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake zig is a shell script")
	}
	cache := t.TempDir()
	t.Setenv("MYGO_NATIVE_CACHE", cache)

	bin, countFile := t.TempDir(), filepath.Join(t.TempDir(), "builds")
	script := `#!/bin/sh
case "$1" in
version)
	echo "0.16.0-test" ;;
env)
	echo '.global_cache_dir = ""' ;;
build)
	echo x >> "$FAKE_ZIG_BUILDS"
	prefix=""
	for a in "$@"; do
		case "$prev" in
		--prefix) prefix="$a" ;;
		esac
		prev="$a"
	done
	mkdir -p "$prefix/lib"
	cat ../../dep/val.txt > "$prefix/lib/libfoo.dylib" ;;
*)
	exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "zig"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_ZIG_BUILDS", countFile)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	setupCheckout := func(depVal string) (modDir, depFile string) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n\ngo 1.24\n")
		modDir = filepath.Join(root, "mod")
		writeTestFile(t, filepath.Join(modDir, "zig", "build.zig"), "// build\n")
		writeTestFile(t, filepath.Join(modDir, "zig", "build.zig.zon"), `.{ .dependencies = .{ .dep = .{ .path = "../../dep" } } }`)
		depFile = filepath.Join(root, "dep", "val.txt")
		writeTestFile(t, depFile, depVal)
		return modDir, depFile
	}
	builds := func() int {
		data, _ := os.ReadFile(countFile)
		if len(bytes.TrimSpace(data)) == 0 {
			return 0
		}
		return len(strings.Split(strings.TrimSpace(string(data)), "\n"))
	}

	lib := nativelib.Library{Name: "foo", Build: &nativelib.Build{Zig: "./zig"}}
	modA, depA := setupCheckout("I1")
	modB, _ := setupCheckout("I2")

	// Step 1: checkout A builds from inputs I1.
	outA, err := buildNative(modA, lib, "darwin", "arm64", "")
	if err != nil {
		t.Fatalf("step 1 (A builds I1): %v", err)
	}
	if got, _ := os.ReadFile(outA); string(got) != "I1" {
		t.Fatalf("step 1: A holds %q, want I1", got)
	}
	if n := builds(); n != 1 {
		t.Fatalf("step 1: zig ran %d times, want 1", n)
	}

	// Step 2: checkout B (same library sources, so same cache key) builds
	// from changed inputs I2, replacing the cache entry under that key.
	outB, err := buildNative(modB, lib, "darwin", "arm64", "")
	if err != nil {
		t.Fatalf("step 2 (B builds I2): %v", err)
	}
	if got, _ := os.ReadFile(outB); string(got) != "I2" {
		t.Fatalf("step 2: B holds %q, want I2", got)
	}
	if n := builds(); n != 2 {
		t.Fatalf("step 2: zig ran %d times, want 2", n)
	}

	// Step 3: checkout A now also has I2 and builds; it hits the cache
	// and must replace A's I1 library with I2.
	writeTestFile(t, depA, "I2")
	outA, err = buildNative(modA, lib, "darwin", "arm64", "")
	if err != nil {
		t.Fatalf("step 3 (A builds after merge to I2): %v", err)
	}
	if n := builds(); n != 2 {
		t.Fatalf("step 3: zig ran %d times, want 2 (cached)", n)
	}
	if got, _ := os.ReadFile(outA); string(got) != "I2" {
		t.Fatalf("step 3: A holds %q, want I2", got)
	}

	// Unchanged inputs skip both the build and the copy.
	before, err := os.Stat(outA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := buildNative(modA, lib, "darwin", "arm64", ""); err != nil {
		t.Fatalf("step 4 (A unchanged): %v", err)
	}
	after, err := os.Stat(outA)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("unchanged inputs recopied the library")
	}

	// A pre-upgrade stamp containing only the bare cache key is not
	// mistaken for fresh.
	srcA := filepath.Join(modA, "zig")
	hash, err := nativelib.SourceHash(srcA, lib.Build)
	if err != nil {
		t.Fatal(err)
	}
	bareKey := nativeCacheKey("zig foo darwin arm64", hash, lib.Build.MinMacOS(""), nativeToolchain("zig", srcA, "darwin", "arm64"))
	writeTestFile(t, outA, "stale pre-upgrade")
	markInstalled(filepath.Dir(outA), lib.Name, bareKey)
	if _, err := buildNative(modA, lib, "darwin", "arm64", ""); err != nil {
		t.Fatalf("pre-upgrade stamp: %v", err)
	}
	if got, _ := os.ReadFile(outA); string(got) != "I2" {
		t.Fatalf("pre-upgrade stamp: A holds %q, want I2", got)
	}
}

// installLocal replaces a cached Swift library when its external path
// dependencies changed under the same cache key.
func TestNativeCacheStaleInstallSwift(t *testing.T) {
	toolchain := swiftToolchain()
	if toolchain == "" {
		t.Skip("no swift toolchain")
	}
	cache := t.TempDir()
	t.Setenv("MYGO_NATIVE_CACHE", cache)

	setupCheckout := func(depVal string) (modDir, srcDir, depDir string) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n\ngo 1.24\n")
		modDir = filepath.Join(root, "mod")
		srcDir = filepath.Join(modDir, "swift")
		writeTestFile(t, filepath.Join(srcDir, "Package.swift"), "a")
		depDir = filepath.Join(root, "dep")
		writeTestFile(t, filepath.Join(depDir, "Sources", "B.swift"), depVal)
		return modDir, srcDir, depDir
	}

	modA, srcA, depA := setupCheckout("I1")
	_, srcB, depB := setupCheckout("I2")

	libFile := nativelib.FileName("Foo", runtime.GOOS)
	libI1 := filepath.Join(t.TempDir(), libFile)
	libI2 := filepath.Join(t.TempDir(), libFile)
	writeTestFile(t, libI1, "I1")
	writeTestFile(t, libI2, "I2")

	group := strings.Join([]string{"swift", "Foo", runtime.GOOS, runtime.GOARCH, "debug"}, " ")
	tc := toolchain
	if f := swiftFlags(); f != nil {
		tc += "\nMYGO_SWIFT_FLAGS=" + strings.Join(f, " ")
	}
	cacheKey := nativeCacheKey(group, "Foo-key", tc)

	// Step 1: cache holds I1, checkout A installs it.
	if _, _, err := storeNativeCache(cacheKey, srcA, nativeCacheEntry{Group: group, Lib: libFile}, []string{libI1}, []string{depA}); err != nil {
		t.Fatal(err)
	}
	tk := con.start("test")
	defer tk.stop()
	b1, cached, err := swiftProduct(modA, srcA, "Foo", "Foo", nil, "Foo-key", runtime.GOARCH, "debug", runtime.GOOS == "linux", tk)
	if err != nil || !cached {
		t.Fatalf("step 1 swiftProduct: cached=%v, err=%v", cached, err)
	}
	if err := installLocal(modA, b1); err != nil {
		t.Fatal(err)
	}
	localA := filepath.Join(nativelib.LocalDir(filepath.Dir(modA), runtime.GOOS, runtime.GOARCH), libFile)
	if got, _ := os.ReadFile(localA); string(got) != "I1" {
		t.Fatalf("step 1: A holds %q, want I1", got)
	}

	// Step 2: checkout B stores I2 under the same cache key.
	if _, _, err := storeNativeCache(cacheKey, srcB, nativeCacheEntry{Group: group, Lib: libFile}, []string{libI2}, []string{depB}); err != nil {
		t.Fatal(err)
	}

	// Step 3: checkout A now has I2, hits the cache, and installLocal
	// must replace A's I1 library with I2.
	writeTestFile(t, filepath.Join(depA, "Sources", "B.swift"), "I2")
	b2, cached, err := swiftProduct(modA, srcA, "Foo", "Foo", nil, "Foo-key", runtime.GOARCH, "debug", runtime.GOOS == "linux", tk)
	if err != nil || !cached {
		t.Fatalf("step 3 swiftProduct: cached=%v, err=%v", cached, err)
	}
	if err := installLocal(modA, b2); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(localA); string(got) != "I2" {
		t.Fatalf("step 3: A holds %q, want I2", got)
	}

	// Unchanged inputs skip the copy.
	before, err := os.Stat(localA)
	if err != nil {
		t.Fatal(err)
	}
	if err := installLocal(modA, b2); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(localA)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("unchanged inputs recopied the Swift library")
	}
}

// storeNativeCache and lookupNativeCache work when src is relative (and
// when inputs are absolute, as cargo metadata reports them) or reached
// through a symlink.
func TestNativeCacheRelativeSrc(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("MYGO_NATIVE_CACHE", cache)
	work := t.TempDir()
	t.Chdir(work)

	writeTestFile(t, filepath.Join("one", "mod", "rust", "Cargo.toml"), "a")
	writeTestFile(t, filepath.Join("one", "dep", "lib.rs"), "b")
	writeTestFile(t, filepath.Join("two", "mod", "rust", "Cargo.toml"), "a")
	writeTestFile(t, filepath.Join("two", "dep", "lib.rs"), "b")
	built := filepath.Join(t.TempDir(), "libA.dylib")
	writeTestFile(t, built, "the library")

	srcRel := filepath.Join("one", "mod", "rust")
	depAbs, err := filepath.Abs(filepath.Join("one", "dep"))
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(depAbs); err == nil {
		depAbs = real
	}

	key := nativeCacheKey("cargo A darwin arm64", "hash", "toolchain")
	files, _, err := storeNativeCache(key, srcRel, nativeCacheEntry{Group: "g", Lib: "libA.dylib"}, []string{built}, []string{depAbs})
	if err != nil || files == "" {
		t.Fatalf("store with relative src: %q, %v", files, err)
	}

	if _, _, ok := lookupNativeCache(key, srcRel); !ok {
		t.Fatal("lookup with relative src missed")
	}
	otherRel := filepath.Join("two", "mod", "rust")
	if _, _, ok := lookupNativeCache(key, otherRel); !ok {
		t.Fatal("lookup from other relative checkout missed")
	}
	writeTestFile(t, filepath.Join("two", "dep", "lib.rs"), "b changed")
	if _, _, ok := lookupNativeCache(key, otherRel); ok {
		t.Fatal("lookup from other relative checkout hit after dep changed")
	}
	if _, _, ok := lookupNativeCache(key, srcRel); !ok {
		t.Fatal("lookup from unchanged relative checkout missed")
	}

	// Lookup through a symlinked relative src resolves inputs from the
	// real directory, not lexically from the link's parent.
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(work, "one", "mod"), filepath.Join(work, "link")); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := lookupNativeCache(key, filepath.Join("link", "rust")); !ok {
			t.Fatal("lookup through symlinked relative src missed")
		}
	}
}

// The cache keeps the few most recently used builds of a library, and
// none unused for long.
func TestNativeCachePrune(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("MYGO_NATIVE_CACHE", cache)
	src := t.TempDir()
	built := filepath.Join(t.TempDir(), "libA.dylib")
	writeTestFile(t, built, "x")
	store := func(key, group string, age time.Duration) {
		t.Helper()
		if _, _, err := storeNativeCache(key, src, nativeCacheEntry{Group: group, Lib: "libA.dylib"}, []string{built}, nil); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(cache, key, "entry.json"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	store("old", "other", nativeCacheAge+time.Hour)
	store("b1", "b", 5*time.Hour)
	store("b2", "b", 4*time.Hour)
	store("b3", "b", 3*time.Hour)
	// Used again, b1 is the most recent.
	if _, _, ok := lookupNativeCache("b1", src); !ok {
		t.Fatal("b1 is gone")
	}
	store("b4", "b", 0)
	var left []string
	entries, _ := os.ReadDir(cache)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if want := []string{"b1", "b3", "b4"}; !slices.Equal(left, want) {
		t.Fatalf("left %v, want %v", left, want)
	}
}

func TestZigPathDeps(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "mod", "zig")
	writeTestFile(t, filepath.Join(src, "build.zig.zon"), `.{
    .name = .mod,
    .paths = .{ "build.zig", "src" },
    .dependencies = .{
        .inner = .{ .path = "vendor/inner" },
        .shared = .{ .path = "../../shared" },
        .remote = .{ .url = "https://example.com/x.tar.gz", .hash = "x" },
    },
}`)
	writeTestFile(t, filepath.Join(root, "shared", "build.zig.zon"), `.{ .dependencies = .{ .more = .{ .path = "../more" } } }`)
	writeTestFile(t, filepath.Join(root, "more", "build.zig"), "")
	writeTestFile(t, filepath.Join(src, "vendor", "inner", "build.zig"), "")
	deps, err := zigPathDeps(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(root, "shared"), filepath.Join(root, "more")}
	if !slices.Equal(realPaths(deps), realPaths(want)) {
		t.Fatalf("deps %v, want %v", deps, want)
	}
}

func TestCargoPathDeps(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("no cargo")
	}
	root := t.TempDir()
	src := filepath.Join(root, "mod", "rust")
	writeTestFile(t, filepath.Join(src, "Cargo.toml"), "[package]\nname = \"a\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\ncrate-type = [\"cdylib\"]\n\n[dependencies]\nb = { path = \"../../b\" }\n\n[workspace]\n")
	writeTestFile(t, filepath.Join(src, "src", "lib.rs"), "")
	writeTestFile(t, filepath.Join(root, "b", "Cargo.toml"), "[package]\nname = \"b\"\nversion = \"0.1.0\"\nedition = \"2021\"\n")
	writeTestFile(t, filepath.Join(root, "b", "src", "lib.rs"), "")
	deps, err := cargoPathDeps(src, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(root, "b")}; !slices.Equal(realPaths(deps), realPaths(want)) {
		t.Fatalf("deps %v, want %v", deps, want)
	}
}

func TestSwiftPathDeps(t *testing.T) {
	if _, err := exec.LookPath("swift"); err != nil || runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("no swift")
	}
	root := t.TempDir()
	src := filepath.Join(root, "mod", "swift")
	writeTestFile(t, filepath.Join(src, "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "A", products: [.library(name: "A", type: .dynamic, targets: ["A"])],
    dependencies: [.package(path: "../../b")],
    targets: [.target(name: "A", dependencies: [.product(name: "B", package: "b")])])
`)
	writeTestFile(t, filepath.Join(src, "Sources", "A", "A.swift"), "import B\n")
	writeTestFile(t, filepath.Join(root, "b", "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "B", products: [.library(name: "B", targets: ["B"])], targets: [.target(name: "B")])
`)
	writeTestFile(t, filepath.Join(root, "b", "Sources", "B", "B.swift"), "")
	scratch := []string{"--scratch-path", filepath.Join(src, ".build", "mygo-debug")}
	deps, err := swiftPathDeps(src, scratch)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(root, "b")}; !slices.Equal(realPaths(deps), realPaths(want)) {
		t.Fatalf("deps %v, want %v", deps, want)
	}
	// A package that uses none is not asked.
	writeTestFile(t, filepath.Join(root, "b", "Package.swift"), "")
	if deps, err := swiftPathDeps(filepath.Join(root, "b"), nil); err != nil || deps != nil {
		t.Fatalf("a package without path dependencies: %v, %v", deps, err)
	}
}

func realPaths(paths []string) []string {
	var out []string
	for _, p := range paths {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		out = append(out, p)
	}
	return out
}

// A build's output shows as its step's detail, line by line.
func TestBuildProgress(t *testing.T) {
	tk := con.start("Building")
	defer tk.stop()
	p := &progress{t: tk}
	p.Write([]byte("Fetching https://github.com/ml-explore/mlx-swift\n[1/12] Comp"))
	if tk.detail != "Fetching https://github.com/ml-explore/mlx-swift" {
		t.Fatalf("detail %q", tk.detail)
	}
	p.Write([]byte("iling Cmlx \x1b[1mmlx.cpp\x1b[0m\r\n\n"))
	if tk.detail != "[1/12] Compiling Cmlx mlx.cpp" {
		t.Fatalf("detail %q", tk.detail)
	}
	if p.String() != "Fetching https://github.com/ml-explore/mlx-swift\n[1/12] Compiling Cmlx \x1b[1mmlx.cpp\x1b[0m\r\n\n" {
		t.Fatalf("output %q", p.String())
	}
}
