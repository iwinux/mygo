package text

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sampleAndroidFontsXML = `<?xml version="1.0" encoding="utf-8"?>
<familyset version="23">
    <family name="sans-serif">
        <font weight="400" style="normal">Roboto-Regular.ttf</font>
        <font weight="700" style="normal">Roboto-Bold.ttf</font>
    </family>
    <alias name="arial" to="sans-serif" />
    <alias name="helvetica" to="sans-serif" />
    <family name="sans-serif-condensed">
        <font weight="400" style="normal">RobotoCondensed-Regular.ttf</font>
    </family>
    <family name="roboto-flex">
        <font weight="400" style="normal">RobotoFlex-Regular.ttf</font>
    </family>
    <family name="source-sans-pro">
        <font weight="400" style="normal">SourceSansPro-Regular.ttf</font>
    </family>
    <family name="serif">
        <font weight="400" style="normal">NotoSerif-Regular.ttf</font>
    </family>
    <family name="monospace">
        <font weight="400" style="normal">DroidSansMono.ttf</font>
    </family>
    <family name="serif-monospace">
        <font weight="400" style="normal">CutiveMono.ttf</font>
    </family>
    <alias name="courier" to="serif-monospace" />
    <family name="casual">
        <font weight="400" style="normal">ComingSoon.ttf</font>
    </family>
    <family name="cursive">
        <font weight="400" style="normal">DancingScript-Regular.ttf</font>
    </family>
    <family name="sans-serif-smallcaps">
        <font weight="400" style="normal">CarroisGothicSC-Regular.ttf</font>
    </family>
    <!-- duplicate name should only appear once -->
    <family name="Serif">
        <font weight="400" style="normal">NotoSerif-Regular.ttf</font>
    </family>
    <!-- unnamed script fallback families must be skipped -->
    <family lang="und-Arab">
        <font weight="400" style="normal">NotoNaskhArabic-Regular.ttf</font>
    </family>
    <family>
        <font weight="400" style="normal">NotoColorEmoji.ttf</font>
    </family>
</familyset>
`

const sampleAndroidFontsCustomizationXML = `<?xml version="1.0" encoding="utf-8"?>
<fonts-modification version="1">
    <family customizationType="new-named-family" name="google-sans">
        <font weight="400" style="normal">GoogleSans-Regular.ttf</font>
        <font weight="700" style="normal">GoogleSans-Bold.ttf</font>
    </family>
    <alias name="google-sans-text" to="google-sans" />
    <family customizationType="new-fallback-family" fallbackFor="sans-serif">
        <font weight="400" style="normal">CustomFallback.ttf</font>
    </family>
    <!-- repeat of a base family should deduplicate across files -->
    <family customizationType="new-named-family" name="sans-serif">
        <font weight="400" style="normal">OEMSans.ttf</font>
    </family>
</fonts-modification>
`

func TestParseAndroidFontFamilies(t *testing.T) {
	got, err := parseAndroidFontFamilies([]byte(sampleAndroidFontsXML))
	if err != nil {
		t.Fatalf("parseAndroidFontFamilies(fonts.xml): %v", err)
	}
	want := []string{
		"sans-serif",
		"sans-serif-condensed",
		"roboto-flex",
		"source-sans-pro",
		"serif",
		"monospace",
		"serif-monospace",
		"casual",
		"cursive",
		"sans-serif-smallcaps",
	}
	if !slices.Equal(got, want) {
		t.Errorf("fonts.xml names = %v, want %v", got, want)
	}

	gotCustom, err := parseAndroidFontFamilies([]byte(sampleAndroidFontsCustomizationXML))
	if err != nil {
		t.Fatalf("parseAndroidFontFamilies(fonts_customization.xml): %v", err)
	}
	wantCustom := []string{"google-sans", "sans-serif"}
	if !slices.Equal(gotCustom, wantCustom) {
		t.Errorf("fonts_customization.xml names = %v, want %v", gotCustom, wantCustom)
	}

	gotBOM, err := parseAndroidFontFamilies(append([]byte{0xEF, 0xBB, 0xBF}, []byte(sampleAndroidFontsXML)...))
	if err != nil {
		t.Fatalf("parseAndroidFontFamilies(UTF-8 BOM + fonts.xml): %v", err)
	}
	if !slices.Equal(gotBOM, want) {
		t.Errorf("UTF-8 BOM fonts.xml names = %v, want %v", gotBOM, want)
	}

	gotBOMWhitespace, err := parseAndroidFontFamilies([]byte("\xef\xbb\xbf \t\n<familyset><family name=\"sans-serif\"/></familyset>\n "))
	if err != nil {
		t.Fatalf("parseAndroidFontFamilies(UTF-8 BOM + whitespace): %v", err)
	}
	if !slices.Equal(gotBOMWhitespace, []string{"sans-serif"}) {
		t.Errorf("UTF-8 BOM + whitespace names = %v, want [sans-serif]", gotBOMWhitespace)
	}

	for _, bad := range []struct {
		name string
		data string
	}{
		{"empty", ""},
		{"bom only", "\xef\xbb\xbf"},
		{"plain text", "not xml"},
		{"leading text", `junk<familyset><family name="sans-serif"/></familyset>`},
		{"bom with leading text", "\xef\xbb\xbfjunk<familyset><family name=\"sans-serif\"/></familyset>"},
		{"trailing text", `<familyset><family name="sans-serif"/></familyset>trailing`},
		{"unclosed tag", `<familyset><family name="sans-serif">`},
		{"syntax error", `<familyset><family name=sans-serif/></familyset>`},
	} {
		if _, err := parseAndroidFontFamilies([]byte(bad.data)); err == nil {
			t.Errorf("parseAndroidFontFamilies(%s): expected error, got nil", bad.name)
		}
	}
}

func TestReadAndroidFontFamilies(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "fonts.xml")
	custom := filepath.Join(dir, "fonts_customization.xml")
	missing := filepath.Join(dir, "does_not_exist.xml")
	if err := os.WriteFile(base, []byte(sampleAndroidFontsXML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(custom, []byte(sampleAndroidFontsCustomizationXML), 0o644); err != nil {
		t.Fatal(err)
	}

	var logs []string
	logf := func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }

	// Both files present: deduplicates sans-serif across files, no errors logged.
	got := readAndroidFontFamilies([]string{base, custom}, logf)
	if len(logs) != 0 {
		t.Errorf("unexpected logs: %v", logs)
	}
	want := []string{
		"sans-serif",
		"sans-serif-condensed",
		"roboto-flex",
		"source-sans-pro",
		"serif",
		"monospace",
		"serif-monospace",
		"casual",
		"cursive",
		"sans-serif-smallcaps",
		"google-sans",
	}
	if !slices.Equal(got, want) {
		t.Errorf("both files = %v, want %v", got, want)
	}

	// Missing customization file is not an error and logs nothing.
	logs = nil
	gotMissing := readAndroidFontFamilies([]string{base, missing}, logf)
	if len(logs) != 0 {
		t.Errorf("missing file logged unexpectedly: %v", logs)
	}
	if !slices.Equal(gotMissing, want[:10]) {
		t.Errorf("missing customization = %v, want %v", gotMissing, want[:10])
	}

	// Present but malformed XML must be logged, not silently swallowed, while
	// still returning families from valid files.
	badXML := filepath.Join(dir, "bad.xml")
	if err := os.WriteFile(badXML, []byte("<familyset><broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	logs = nil
	gotWithBad := readAndroidFontFamilies([]string{base, badXML}, logf)
	if len(logs) != 1 || !strings.Contains(logs[0], badXML) {
		t.Errorf("malformed file logs = %v, want one error mentioning %s", logs, badXML)
	}
	if !slices.Equal(gotWithBad, want[:10]) {
		t.Errorf("with malformed second file = %v, want %v", gotWithBad, want[:10])
	}

	// Present but unreadable path (directory) must be logged, not silently swallowed.
	unreadable := filepath.Join(dir, "unreadable")
	if err := os.Mkdir(unreadable, 0o755); err != nil {
		t.Fatal(err)
	}
	logs = nil
	gotWithDir := readAndroidFontFamilies([]string{unreadable, custom}, logf)
	if len(logs) != 1 || !strings.Contains(logs[0], unreadable) {
		t.Errorf("unreadable file logs = %v, want one error mentioning %s", logs, unreadable)
	}
	if !slices.Equal(gotWithDir, []string{"google-sans", "sans-serif"}) {
		t.Errorf("with unreadable first file = %v", gotWithDir)
	}
}

func TestAndroidSystemFamilies(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "fonts.xml")
	custom := filepath.Join(dir, "fonts_customization.xml")
	if err := os.WriteFile(base, []byte(sampleAndroidFontsXML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(custom, []byte(sampleAndroidFontsCustomizationXML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Simulate Android host: drops "google-sans" as unresolved, marks
	// monospace and serif-monospace as monospaced.
	check := func(names []string) ([]string, []bool, bool) {
		var resolved []string
		var mono []bool
		for _, n := range names {
			if n == "google-sans" {
				continue
			}
			resolved = append(resolved, n)
			mono = append(mono, n == "monospace" || n == "serif-monospace")
		}
		return resolved, mono, true
	}

	var logs []string
	got := androidSystemFamilies([]string{base, custom}, check, func(f string, a ...any) {
		logs = append(logs, fmt.Sprintf(f, a...))
	})
	if len(logs) != 0 {
		t.Fatalf("unexpected logs: %v", logs)
	}
	want := []FontFamily{
		{Name: "sans-serif"},
		{Name: "sans-serif-condensed"},
		{Name: "roboto-flex"},
		{Name: "source-sans-pro"},
		{Name: "serif"},
		{Name: "monospace", Monospaced: true},
		{Name: "serif-monospace", Monospaced: true},
		{Name: "casual"},
		{Name: "cursive"},
		{Name: "sans-serif-smallcaps"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("androidSystemFamilies = %+v, want %+v", got, want)
	}

	// Unavailable host returns nil.
	if got := androidSystemFamilies([]string{base}, func([]string) ([]string, []bool, bool) { return nil, nil, false }, func(string, ...any) {}); got != nil {
		t.Errorf("unavailable host returned %+v, want nil", got)
	}
}
