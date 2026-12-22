package native

import "testing"

// A module's Android implementation is Kotlin when it has it, else Rust on
// the 64-bit ABIs, as the CLI builds it; a module with neither, or Rust on
// a 32-bit ABI, is unsupported there.
func TestAndroidLanguage(t *testing.T) {
	for _, tt := range []struct {
		langs  []string
		goarch string
		want   string
	}{
		{[]string{"kotlin"}, "arm64", "kotlin"},
		{[]string{"kotlin"}, "arm", "kotlin"},
		{[]string{"rust"}, "arm64", "rust"},
		{[]string{"rust"}, "amd64", "rust"},
		{[]string{"rust"}, "arm", ""},
		{[]string{"kotlin", "rust"}, "arm64", "kotlin"},
		{[]string{"kotlin", "rust"}, "arm", "kotlin"},
		{[]string{"rust", "kotlin"}, "amd64", "kotlin"},
		{[]string{"rust", "zig"}, "arm64", "rust"},
		{[]string{"rust", "zig"}, "arm", ""},
		{[]string{"kotlin", "rust", "zig"}, "arm64", "kotlin"},
		{[]string{"zig"}, "arm64", ""},
		{[]string{"swift"}, "arm64", ""},
		{[]string{"swift", "rust"}, "arm64", "rust"},
		{[]string{"swift", "rust"}, "arm", ""},
		{nil, "arm64", ""},
	} {
		if got := androidLanguage(tt.langs, tt.goarch); got != tt.want {
			t.Errorf("androidLanguage(%v, %s) = %q, want %q", tt.langs, tt.goarch, got, tt.want)
		}
		if got, want := supportedOn("android", tt.goarch, tt.langs, nil, func() bool { return true }), tt.want != ""; got != want {
			t.Errorf("supportedOn(android, %s, %v) = %v, want %v", tt.goarch, tt.langs, got, want)
		}
	}
	// Swift on iOS still needs a package that names iOS.
	if supportedOn("ios", "arm64", []string{"swift"}, []string{"macos"}, func() bool { return true }) {
		t.Error("Swift for macOS alone reported supported on iOS")
	}
	if !supportedOn("ios", "arm64", []string{"swift"}, []string{"ios"}, func() bool { return true }) {
		t.Error("Swift for iOS reported unsupported on iOS")
	}
}
