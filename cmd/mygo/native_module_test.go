package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeLangs makes a module directory with the files that name its
// language implementations.
func writeLangs(t *testing.T, dir string, langs ...string) {
	t.Helper()
	files := map[string]string{
		"kotlin": "kotlin/build.gradle.kts",
		"rust":   "rust/Cargo.toml",
		"zig":    "zig/build.zig",
		"swift":  "swift/Package.swift",
	}
	for _, l := range langs {
		p := filepath.Join(dir, filepath.FromSlash(files[l]))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		content := "// a module in " + l + "\n"
		if l == "swift" {
			content = "// swift-tools-version: 6.0\n// platforms: [.macOS(.v13), .iOS(.v16)]\n"
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestModuleLangAndroid(t *testing.T) {
	for _, tt := range []struct {
		langs []string
		lang  string
		want  string
	}{
		{[]string{"kotlin"}, "", "kotlin"},
		{[]string{"rust"}, "", "rust"},
		{[]string{"kotlin", "rust"}, "", "kotlin"},
		{[]string{"rust", "kotlin"}, "", "kotlin"},
		{[]string{"rust", "zig"}, "", "rust"},
		{[]string{"zig"}, "", ""}, // Zig does not build for Android
		{[]string{"swift"}, "", ""},
		{[]string{"swift", "rust"}, "", "rust"},
		{[]string{"kotlin", "rust", "zig"}, "rust", "rust"},
		{[]string{"rust"}, "kotlin", ""},
		{[]string{"rust", "zig"}, "zig", ""},
		{[]string{"kotlin"}, "swift", ""},
	} {
		dir := t.TempDir()
		writeLangs(t, dir, tt.langs...)
		if got := moduleLang(dir, "android", tt.lang); got != tt.want {
			t.Errorf("moduleLang(%v, android, %q) = %q, want %q", tt.langs, tt.lang, got, tt.want)
		}
	}
}

func TestModuleLangPhonesStillChooseTheirLanguage(t *testing.T) {
	dir := t.TempDir()
	writeLangs(t, dir, "swift", "rust")
	if got := moduleLang(dir, "ios", ""); got != "swift" {
		t.Errorf("moduleLang(swift+rust, ios) = %q, want swift", got)
	}
	if got := moduleLang(dir, "darwin", ""); got != "swift" {
		t.Errorf("moduleLang(swift+rust, darwin) = %q, want swift", got)
	}
	dir = t.TempDir()
	writeLangs(t, dir, "rust", "zig")
	if got := moduleLang(dir, "darwin", ""); got != "rust" {
		t.Errorf("moduleLang(rust+zig, darwin) = %q, want rust", got)
	}
	if got := moduleLang(dir, "linux", ""); got != "rust" {
		t.Errorf("moduleLang(rust+zig, linux) = %q, want rust", got)
	}
}
