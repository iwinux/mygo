package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/nativegen"
	"github.com/egoist/mygo/internal/nativelib"
)

// Android builds a native module's Rust with the app: cargo cross-compiles
// the crate with the NDK's clang as linker, for each ABI Go was built for,
// and the library goes into jniLibs beside the app's Go library, where
// Gradle packs it into the APK (lib/<abi>/lib<Name>.so) and the installer
// puts it in the app's native library directory. A release build uses
// cargo's release profile and strips the library with the NDK's
// llvm-strip; a development build keeps its symbols. The builds are kept
// in the user's cache as desktops' are (native_cache.go).

// androidRustTarget returns the Rust target triple of an Android ABI.
func androidRustTarget(abi string) (string, error) {
	for _, a := range androidABIs {
		if a.abi == abi {
			return a.rust, nil
		}
	}
	return "", fmt.Errorf("unknown Android ABI %q", abi)
}

// androidRustABI refuses a Rust native module named name on a 32-bit
// Android ABI: package ffi calls libraries only on 64-bit ABIs, so a
// build for armeabi-v7a would load on a phone where the module cannot
// run.
func androidRustABI(name, abi string) error {
	for _, a := range androidABIs {
		if a.abi != abi {
			continue
		}
		if a.goarch == "arm" {
			return fmt.Errorf("native module %s is implemented in Rust, which runs only on 64-bit Android ABIs, not %s (32-bit): leave arm out of android.abis (for example [\"arm64-v8a\", \"x86_64\"]), or implement the module in Kotlin (kotlin/)", name, abi)
		}
		return nil
	}
	return fmt.Errorf("unknown Android ABI %q", abi)
}

// ndkTool returns the path of a tool in the NDK's LLVM bin directory.
func (t *androidToolchain) ndkTool(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(t.ndkBin, name)
}

// clangxx returns the NDK's C++ compiler for abi.
func (t *androidToolchain) clangxx(c *Config, abi string) string {
	cc := t.clang(c, abi)
	if runtime.GOOS == "windows" {
		return strings.TrimSuffix(cc, ".cmd") + "++.cmd"
	}
	return cc + "++"
}

// androidRustPlan is what builds a native module's Rust crate for one
// Android ABI: cargo's arguments and environment, the strip command of a
// release build and the library's place in jniLibs.
type androidRustPlan struct {
	Name      string
	ABI       string
	Target    string // Rust target triple
	Dir       string // the crate's directory
	Manifest  string
	Dest      string // jniLibs/<abi>/lib<Name>.so
	Args      []string
	Env       []string // added to the process's environment
	Linker    string
	Release   bool
	Strip     string   // the NDK's llvm-strip for a release build, "" for a debug one
	StripArgs []string // its arguments, then the built library
}

// androidRustBuildPlan returns how the Rust library lib of the native
// module name builds for abi from the crate in dir into jniLibs, with
// cargo's target directory targetDir. debug builds cargo's debug profile
// and leaves the library unstripped.
func androidRustBuildPlan(t *androidToolchain, c *Config, lib nativelib.Library, name, dir, abi, jniLibs, targetDir string, debug bool) (androidRustPlan, error) {
	if err := androidRustABI(name, abi); err != nil {
		return androidRustPlan{}, err
	}
	target, err := androidRustTarget(abi)
	if err != nil {
		return androidRustPlan{}, err
	}
	linker := t.clang(c, abi)
	targetEnv := strings.ToUpper(strings.ReplaceAll(target, "-", "_"))
	targetLower := strings.ToLower(targetEnv)
	manifest := filepath.Join(dir, "Cargo.toml")
	args := []string{"build", "--lib", "--manifest-path", manifest, "--target", target, "--message-format=json-render-diagnostics"}
	if !debug && !slices.ContainsFunc(lib.Build.Args, func(a string) bool {
		return a == "--release" || a == "-r" || a == "--profile" || strings.HasPrefix(a, "--profile=")
	}) {
		args = append(args, "--release")
	}
	args = append(args, lib.Build.Args...)
	env := []string{
		"CARGO_TARGET_DIR=" + targetDir,
		"CARGO_TARGET_" + targetEnv + "_LINKER=" + linker,
		// For crates with C or C++ of their own (the cc crate).
		"CC_" + targetLower + "=" + linker,
		"CXX_" + targetLower + "=" + t.clangxx(c, abi),
		"AR_" + targetLower + "=" + t.ndkTool("llvm-ar"),
	}
	plan := androidRustPlan{
		Name:     name,
		ABI:      abi,
		Target:   target,
		Dir:      dir,
		Manifest: manifest,
		Dest:     filepath.Join(jniLibs, abi, nativelib.FileName(name, "android")),
		Args:     args,
		Env:      env,
		Linker:   linker,
		Release:  !debug,
	}
	if !debug {
		plan.Strip = t.ndkTool("llvm-strip")
		plan.StripArgs = []string{"--strip-unneeded"}
	}
	return plan, nil
}

// androidRustModules returns the modules implemented in Rust on Android.
func androidRustModules(mods []*phoneModule) []*phoneModule {
	var rust []*phoneModule
	for _, p := range mods {
		if p.lang == "rust" {
			rust = append(rust, p)
		}
	}
	return rust
}

// buildRustModules builds the Rust implementations of the app's native
// modules for abis into jniLibs, one lib<Name>.so per ABI.
func (t *androidToolchain) buildRustModules(ctx context.Context, c *Config, mods []*phoneModule, dir, jniLibs string, abis []string, debug bool, tk *task) error {
	rust := androidRustModules(mods)
	if len(rust) == 0 {
		return nil
	}
	for _, p := range rust {
		for _, abi := range abis {
			if err := androidRustABI(p.m.Name, abi); err != nil {
				return err
			}
		}
	}
	if _, err := exec.LookPath("cargo"); err != nil {
		return errors.New("the app's native modules are Rust crates, which build with cargo: install Rust (https://rustup.rs)")
	}
	targetDir := filepath.Join(c.root, ".mygo", "native", "cargo")
	for _, p := range rust {
		lib, err := moduleLibrary(p.m, "rust")
		if err != nil {
			return err
		}
		src, err := rustModuleSource(p, dir)
		if err != nil {
			return err
		}
		for _, abi := range abis {
			if err := t.buildRustModule(ctx, c, p.m, lib, src, abi, jniLibs, targetDir, debug, tk); err != nil {
				return err
			}
		}
	}
	return nil
}

// rustModuleSource returns the directory of the module's Rust crate to
// build: its own for a package the app may write, else a writable copy of
// the module cache's, as Gradle needs for its Kotlin.
func rustModuleSource(p *phoneModule, dir string) (string, error) {
	src := filepath.Join(p.m.Dir, "rust")
	if p.local {
		return src, nil
	}
	dst := filepath.Join(dir, "modules", "rust-"+strings.ReplaceAll(p.m.Package, "_", "-"))
	if err := copyRustTree(src, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// copyRustTree copies a Rust crate from src to dst, leaving out its
// target directory.
func copyRustTree(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if d.IsDir() && d.Name() == "target" {
			return filepath.SkipDir
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, out, info.Mode().Perm())
	})
}

// androidRustToolchain identifies what builds the crate in src for abi:
// rustc, cargo, the NDK's clang and the environment that changes what
// cargo compiles; "" when it cannot tell, which keeps the build out of the
// cache.
func androidRustToolchain(t *androidToolchain, c *Config, src, abi string) string {
	rustc := toolVersion(src, "rustc", "-vV")
	cargo := toolVersion(src, "cargo", "-V")
	if rustc == "" || cargo == "" {
		return ""
	}
	parts := []string{rustc, cargo, toolVersion("", t.clang(c, abi), "--version")}
	for _, k := range []string{"RUSTFLAGS", "CARGO_ENCODED_RUSTFLAGS", "CARGO_BUILD_RUSTFLAGS", "RUSTC", "RUSTC_WRAPPER", "CC", "CFLAGS", "CXX", "CXXFLAGS"} {
		parts = append(parts, k+"="+os.Getenv(k))
	}
	return strings.Join(parts, "\n")
}

// buildRustModule builds one Rust module's crate for abi, strips it for a
// release build, and puts lib<Name>.so in jniLibs/<abi>, taking the build
// from the cache while it matches the sources and the toolchain.
func (t *androidToolchain) buildRustModule(ctx context.Context, c *Config, m *nativegen.Module, lib nativelib.Library, src, abi, jniLibs, targetDir string, debug bool, tk *task) error {
	plan, err := androidRustBuildPlan(t, c, lib, m.Name, src, abi, jniLibs, targetDir, debug)
	if err != nil {
		return err
	}
	what := fmt.Sprintf("%s for android/%s", m.Name, abi)
	profile := "release"
	if debug {
		profile = "debug"
	}
	group := strings.Join([]string{"cargo", lib.Name, "android", abi, profile}, " ")
	var key string
	if hash, err := nativelib.SourceHash(src, lib.Build); err == nil {
		if toolchain := androidRustToolchain(t, c, src, abi); toolchain != "" {
			key = nativeCacheKey(group, hash, toolchain)
		}
	}
	if key != "" {
		if files, e, ok := lookupNativeCache(key, src); ok {
			if err := replaceFile(filepath.Join(files, e.Lib), plan.Dest); err != nil {
				return fmt.Errorf("native module %s: %w", m.Name, err)
			}
			logf("Built %s  %s", what, dim("cached"))
			return nil
		}
	}
	tk.set("building Rust module " + m.Name + " for " + abi)
	cmd := exec.CommandContext(ctx, "cargo", plan.Args...)
	cmd.Dir = src
	cmd.Env = append(os.Environ(), plan.Env...)
	var stdout bytes.Buffer
	stderr := &progress{t: tk}
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Run(); err != nil {
		msg := tail(stderr.String(), 40)
		if strings.Contains(msg, "target may not be installed") {
			msg += "\n\nInstall the target with: rustup target add " + plan.Target
		}
		return fmt.Errorf("cargo build of native module %s for android/%s: %v\n%s", m.Name, abi, err, msg)
	}
	built := cargoArtifact(stdout.Bytes(), plan.Manifest, nativelib.Ext("android"))
	if built == "" {
		return fmt.Errorf("%s builds no dynamic library for android/%s: add crate-type = [\"cdylib\"] under [lib]", plan.Manifest, abi)
	}
	if plan.Strip != "" {
		if out, err := exec.CommandContext(ctx, plan.Strip, append(plan.StripArgs, built)...).CombinedOutput(); err != nil {
			return fmt.Errorf("stripping %s with %s: %v\n%s", filepath.Base(built), plan.Strip, err, strings.TrimSpace(string(out)))
		}
	}
	if err := os.MkdirAll(filepath.Dir(plan.Dest), 0o755); err != nil {
		return err
	}
	if err := replaceFile(built, plan.Dest); err != nil {
		return fmt.Errorf("native module %s: %w", m.Name, err)
	}
	if key != "" {
		inputs, err := cargoPathDeps(src, plan.Target)
		if err != nil {
			warnf("Keeping the build of %s in the cache: %v", what, err)
		} else if _, _, err := storeNativeCache(key, src, nativeCacheEntry{Group: group, Lib: filepath.Base(built)}, []string{built}, inputs); err != nil {
			warnf("Keeping the build of %s in the cache: %v", what, err)
		}
	}
	return nil
}

// cargoArtifact returns the cdylib cargo built for the crate whose
// manifest is manifest, from its JSON messages.
func cargoArtifact(stdout []byte, manifest, ext string) string {
	want, err := filepath.Abs(manifest)
	if err != nil {
		return ""
	}
	var found string
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		var m struct {
			Reason       string `json:"reason"`
			ManifestPath string `json:"manifest_path"`
			Target       struct {
				Kind []string `json:"kind"`
			} `json:"target"`
			Filenames []string `json:"filenames"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil || m.Reason != "compiler-artifact" || !slices.Contains(m.Target.Kind, "cdylib") || !sameFile(m.ManifestPath, want) {
			continue
		}
		for _, f := range m.Filenames {
			if strings.HasSuffix(f, ext) {
				found = f
			}
		}
	}
	return found
}
