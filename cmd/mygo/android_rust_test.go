package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/nativegen"
	"github.com/egoist/mygo/internal/nativelib"
)

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok {
			m[k] = v
		}
	}
	return m
}

// The cargo command and environment of a Rust module for Android: the
// target triple, the NDK's clang as linker, the profile, llvm-strip and
// the library's destination in jniLibs.
func TestAndroidRustBuildPlan(t *testing.T) {
	ndkBin := filepath.Join(t.TempDir(), "ndk", "toolchains", "llvm", "prebuilt", "darwin-x86_64", "bin")
	tc := &androidToolchain{ndkBin: ndkBin}
	c := &Config{Android: Android{MinSdk: 26}}
	lib := nativelib.Library{Name: "Echo", Build: &nativelib.Build{Cargo: "./rust"}}
	crate := filepath.Join(t.TempDir(), "echo", "rust")
	jniLibs := filepath.Join(t.TempDir(), "jniLibs")
	targetDir := filepath.Join(t.TempDir(), ".mygo", "native", "cargo")

	plan, err := androidRustBuildPlan(tc, c, lib, "Echo", crate, "arm64-v8a", jniLibs, targetDir, false)
	if err != nil {
		t.Fatal(err)
	}
	linker := tc.clang(c, "arm64-v8a")
	if plan.Target != "aarch64-linux-android" {
		t.Errorf("Target = %q", plan.Target)
	}
	if !strings.Contains(linker, "aarch64-linux-android26-clang") {
		t.Errorf("clang = %q, want the NDK's aarch64-linux-android26-clang", linker)
	}
	if plan.Linker != linker {
		t.Errorf("Linker = %q, want %q", plan.Linker, linker)
	}
	if !plan.Release {
		t.Error("release build not marked release")
	}
	for _, want := range []string{"build", "--lib", "--manifest-path", filepath.Join(crate, "Cargo.toml"), "--target", "aarch64-linux-android", "--message-format=json-render-diagnostics", "--release"} {
		if !slices.Contains(plan.Args, want) {
			t.Errorf("release Args lack %q: %v", want, plan.Args)
		}
	}
	env := envMap(plan.Env)
	for k, want := range map[string]string{
		"CARGO_TARGET_DIR":                          targetDir,
		"CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER": linker,
		"CC_aarch64_linux_android":                  linker,
		"CXX_aarch64_linux_android":                 tc.clangxx(c, "arm64-v8a"),
		"AR_aarch64_linux_android":                  tc.ndkTool("llvm-ar"),
	} {
		if got := env[k]; got != want {
			t.Errorf("Env %s = %q, want %q", k, got, want)
		}
	}
	if plan.Strip != tc.ndkTool("llvm-strip") {
		t.Errorf("Strip = %q, want %q", plan.Strip, tc.ndkTool("llvm-strip"))
	}
	if !slices.Equal(plan.StripArgs, []string{"--strip-unneeded"}) {
		t.Errorf("StripArgs = %q, want --strip-unneeded", plan.StripArgs)
	}
	wantDest := filepath.Join(jniLibs, "arm64-v8a", "libEcho.so")
	if plan.Dest != wantDest {
		t.Errorf("Dest = %q, want %q", plan.Dest, wantDest)
	}

	// A debug build: cargo's debug profile, no strip.
	debug, err := androidRustBuildPlan(tc, c, lib, "Echo", crate, "arm64-v8a", jniLibs, targetDir, true)
	if err != nil {
		t.Fatal(err)
	}
	if debug.Release {
		t.Error("debug build marked release")
	}
	if slices.Contains(debug.Args, "--release") {
		t.Errorf("debug Args have --release: %v", debug.Args)
	}
	if debug.Strip != "" || debug.StripArgs != nil {
		t.Errorf("debug build strips: %q %q", debug.Strip, debug.StripArgs)
	}
	if debug.Dest != wantDest || debug.Linker != linker {
		t.Errorf("debug Dest/Linker = %q %q", debug.Dest, debug.Linker)
	}

	// A profile the build's arguments pick replaces --release.
	profiled := nativelib.Library{Name: "Echo", Build: &nativelib.Build{Cargo: "./rust", Args: []string{"--profile", "dist"}}}
	p, err := androidRustBuildPlan(tc, c, profiled, "Echo", crate, "arm64-v8a", jniLibs, targetDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(p.Args, "--release") || !slices.Contains(p.Args, "--profile") || !slices.Contains(p.Args, "dist") {
		t.Errorf("Args = %v, want --profile dist and no --release", p.Args)
	}
}

func TestAndroidRustTargetsEachABI(t *testing.T) {
	for _, tt := range []struct {
		abi, target, linker, env, dir string
	}{
		{"arm64-v8a", "aarch64-linux-android", "aarch64-linux-android26-clang", "CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER", "arm64-v8a"},
		{"x86_64", "x86_64-linux-android", "x86_64-linux-android26-clang", "CARGO_TARGET_X86_64_LINUX_ANDROID_LINKER", "x86_64"},
	} {
		tc := &androidToolchain{ndkBin: filepath.Join(t.TempDir(), "bin")}
		c := &Config{Android: Android{MinSdk: 26}}
		lib := nativelib.Library{Name: "Echo", Build: &nativelib.Build{Cargo: "./rust"}}
		jniLibs := filepath.Join(t.TempDir(), "jniLibs")
		plan, err := androidRustBuildPlan(tc, c, lib, "Echo", t.TempDir(), tt.abi, jniLibs, t.TempDir(), false)
		if err != nil {
			t.Fatalf("%s: %v", tt.abi, err)
		}
		if plan.Target != tt.target {
			t.Errorf("%s: Target = %q, want %q", tt.abi, plan.Target, tt.target)
		}
		if !strings.Contains(plan.Linker, tt.linker) {
			t.Errorf("%s: Linker = %q, want %q", tt.abi, plan.Linker, tt.linker)
		}
		env := envMap(plan.Env)
		if got := env[tt.env]; got != plan.Linker {
			t.Errorf("%s: Env %s = %q, want %q", tt.abi, tt.env, got, plan.Linker)
		}
		if want := filepath.Join(jniLibs, tt.dir, "libEcho.so"); plan.Dest != want {
			t.Errorf("%s: Dest = %q, want %q", tt.abi, plan.Dest, want)
		}
	}
	tc := &androidToolchain{}
	c := &Config{}
	lib := nativelib.Library{Name: "Echo", Build: &nativelib.Build{Cargo: "./rust"}}
	if _, err := androidRustBuildPlan(tc, c, lib, "Echo", t.TempDir(), "mips", t.TempDir(), t.TempDir(), false); err == nil {
		t.Error("no error for an unknown ABI")
	}
}

// Rust libraries run only on Android's 64-bit ABIs: a build for
// armeabi-v7a is refused, naming the module and what to do about it,
// before cargo runs, and building the plan too.
func TestAndroidRustRefuses32Bit(t *testing.T) {
	tc := &androidToolchain{ndkBin: "ndk/bin"}
	c := &Config{Android: Android{MinSdk: 26}}
	lib := nativelib.Library{Name: "Echo", Build: &nativelib.Build{Cargo: "./rust"}}
	if _, err := androidRustBuildPlan(tc, c, lib, "Echo", t.TempDir(), "armeabi-v7a", t.TempDir(), t.TempDir(), false); err == nil {
		t.Fatal("androidRustBuildPlan accepted armeabi-v7a for a Rust module")
	} else {
		for _, want := range []string{"Echo", "armeabi-v7a", "android.abis", "Kotlin"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("plan error %q lacks %q", err, want)
			}
		}
	}
	mods := []*phoneModule{{m: &nativegen.Module{Name: "Echo"}, lang: "rust"}}
	err := tc.buildRustModules(context.Background(), &Config{}, mods, t.TempDir(), t.TempDir(), []string{"arm64-v8a", "armeabi-v7a"}, false, nil)
	if err == nil {
		t.Fatal("buildRustModules accepted armeabi-v7a for a Rust module")
	}
	for _, want := range []string{"Echo", "armeabi-v7a", "android.abis", "Kotlin"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("build error %q lacks %q", err, want)
		}
	}
}

func TestAndroidRustModules(t *testing.T) {
	kotlin := &phoneModule{m: &nativegen.Module{Name: "Kotlin"}, lang: "kotlin"}
	rust := &phoneModule{m: &nativegen.Module{Name: "Rust"}, lang: "rust"}
	got := androidRustModules([]*phoneModule{kotlin, rust})
	if len(got) != 1 || got[0] != rust {
		t.Fatalf("androidRustModules = %v, want only the Rust module", got)
	}
}

// Copying a module cache's Rust crate leaves out target/.
func TestCopyRustTreeSkipsTarget(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "rust")
	for _, rel := range []string{"Cargo.toml", "Cargo.lock", "src/lib.rs", ".cargo/config.toml", "target/debug/libx.so"} {
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyRustTree(src, dst); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"Cargo.toml", "Cargo.lock", "src/lib.rs", ".cargo/config.toml"} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "target")); !os.IsNotExist(err) {
		t.Errorf("target copied: %v", err)
	}
}
