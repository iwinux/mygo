package text

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomediumitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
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
	var reg androidFontRegistry
	got := androidSystemFamilies(
		[]string{base, custom},
		&reg,
		func() ([]androidFontFile, bool) { return nil, true },
		func([]androidSystemFontFace) bool { return true },
		check,
		func(f string, a ...any) {
			logs = append(logs, fmt.Sprintf(f, a...))
		},
	)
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
	var unavailReg androidFontRegistry
	if got := androidSystemFamilies(
		[]string{base},
		&unavailReg,
		func() ([]androidFontFile, bool) { return nil, false },
		func([]androidSystemFontFace) bool { return false },
		func([]string) ([]string, []bool, bool) { return nil, nil, false },
		func(string, ...any) {},
	); got != nil {
		t.Errorf("unavailable host returned %+v, want nil", got)
	}
}

func TestReadOpenTypeFacesRealFonts(t *testing.T) {
	for _, tc := range []struct {
		name       string
		data       []byte
		wantFamily string
		wantWeight int
		wantItalic bool
	}{
		{"Go Regular", goregular.TTF, "Go", 400, false},
		// Go Bold encodes OS/2 usWeightClass 600 in its font table.
		{"Go Bold", gobold.TTF, "Go", 600, false},
		{"Go Italic", goitalic.TTF, "Go", 400, true},
		{"Go Bold Italic", gobolditalic.TTF, "Go", 600, true},
		// Go Medium has no nameID 16, so it uses nameID 1 = "Go Medium".
		{"Go Medium", gomedium.TTF, "Go Medium", 500, false},
		{"Go Medium Italic", gomediumitalic.TTF, "Go Medium", 500, true},
		{"Go Mono", gomono.TTF, "Go Mono", 400, false},
		{"Go Mono Bold", gomonobold.TTF, "Go Mono", 600, false},
	} {
		faces, err := readOpenTypeFaces(bytes.NewReader(tc.data), nil, true)
		if err != nil {
			t.Fatalf("%s: readOpenTypeFaces: %v", tc.name, err)
		}
		if len(faces) != 1 {
			t.Fatalf("%s: got %d faces, want 1", tc.name, len(faces))
		}
		got := faces[0]
		if got.family != tc.wantFamily || got.weight != tc.wantWeight || got.italic != tc.wantItalic || got.ttcIndex != 0 {
			t.Errorf("%s: got %+v, want family=%q weight=%d italic=%v ttcIndex=0", tc.name, got, tc.wantFamily, tc.wantWeight, tc.wantItalic)
		}
	}
}

func TestReadOpenTypeFacesSyntheticCollectionAndVariable(t *testing.T) {
	fontWith := func(tables map[string][]byte) []byte {
		var tags []string
		for tag := range tables {
			tags = append(tags, tag)
		}
		slices.Sort(tags)
		return sfntOf(tags, tables)
	}

	// NameID 16 preferred over NameID 1.
	typographic := fontWith(map[string][]byte{
		"name": nameTableOf(
			nameSpec{3, 1, 1, "Inter SemiBold"},
			nameSpec{3, 1, 16, "Inter"},
		),
		"OS/2": os2Of(600, 5, 0),
		"head": headOf(0),
	})
	faces, err := readOpenTypeFaces(bytes.NewReader(typographic), nil, true)
	if err != nil || len(faces) != 1 || faces[0].family != "Inter" || faces[0].weight != 600 || faces[0].italic {
		t.Fatalf("typographic = %+v, %v", faces, err)
	}

	// Whitespace-only NameID 16 falls back to NameID 1; MacRoman encoding works.
	macFallback := fontWith(map[string][]byte{
		"name": nameTableOf(
			nameSpec{1, 0, 16, "   "},
			nameSpec{1, 0, 1, "Ndot 55"},
		),
		"head": headOf(2), // italic bit in head only
	})
	faces, err = readOpenTypeFaces(bytes.NewReader(macFallback), nil, true)
	if err != nil || len(faces) != 1 || faces[0].family != "Ndot 55" || faces[0].weight != 400 || !faces[0].italic {
		t.Fatalf("macFallback = %+v, %v", faces, err)
	}

	// Variable font fvar 'wght' axis bounds.
	variable := fontWith(map[string][]byte{
		"name": nameTableOf(nameSpec{3, 1, 1, "Roboto Flex"}),
		"OS/2": os2Of(400, 5, 0),
		"fvar": fvarOf(axis{"opsz", 8, 14, 144}, axis{"wght", 100, 400, 900}),
	})
	faces, err = readOpenTypeFaces(bytes.NewReader(variable), nil, true)
	if err != nil || len(faces) != 1 || faces[0].family != "Roboto Flex" || faces[0].wghtMin != 100 || faces[0].wghtMax != 900 {
		t.Fatalf("variable = %+v, %v", faces, err)
	}

	// Collection (.ttc) with two families: reading all faces vs one index.
	face0 := fontWith(map[string][]byte{
		"name": nameTableOf(nameSpec{3, 1, 1, "Noto Sans CJK JP"}),
		"OS/2": os2Of(400, 5, 0),
	})
	face1 := fontWith(map[string][]byte{
		"name": nameTableOf(nameSpec{3, 1, 1, "Noto Sans CJK SC"}),
		"OS/2": os2Of(700, 5, 0),
	})
	ttc := collectionOf(face0, face1)

	allFaces, err := readOpenTypeFaces(bytes.NewReader(ttc), nil, true)
	if err != nil || len(allFaces) != 2 {
		t.Fatalf("ttc all = %+v, %v", allFaces, err)
	}
	if allFaces[0].family != "Noto Sans CJK JP" || allFaces[0].ttcIndex != 0 || allFaces[0].weight != 400 {
		t.Errorf("ttc face 0 = %+v", allFaces[0])
	}
	if allFaces[1].family != "Noto Sans CJK SC" || allFaces[1].ttcIndex != 1 || allFaces[1].weight != 700 {
		t.Errorf("ttc face 1 = %+v", allFaces[1])
	}

	onlyOne, err := readOpenTypeFaces(bytes.NewReader(ttc), []int{1}, false)
	if err != nil || len(onlyOne) != 1 || onlyOne[0].family != "Noto Sans CJK SC" || onlyOne[0].ttcIndex != 1 {
		t.Fatalf("ttc index 1 = %+v, %v", onlyOne, err)
	}
}

func TestDiscoverAndroidSystemFontsGroupingAndMerge(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	goRegPath := writeFile("Go-Regular.ttf", goregular.TTF)
	goBoldPath := writeFile("Go-Bold.ttf", gobold.TTF)
	goItalPath := writeFile("Go-Italic.ttf", goitalic.TTF)
	goBoldItalPath := writeFile("Go-BoldItalic.ttf", gobolditalic.TTF)
	goMonoPath := writeFile("Go-Mono.ttf", gomono.TTF)

	// Collection with two families (scanned with ttcIndex = -1 as on API < 29).
	ttcFont := collectionOf(
		sfntOf([]string{"OS/2", "name"}, map[string][]byte{
			"OS/2": os2Of(400, 5, 0),
			"name": nameTableOf(nameSpec{3, 1, 1, "Noto Sans CJK JP"}),
		}),
		sfntOf([]string{"OS/2", "name"}, map[string][]byte{
			"OS/2": os2Of(400, 5, 0),
			"name": nameTableOf(nameSpec{3, 1, 1, "Noto Sans CJK SC"}),
		}),
	)
	ttcPath := writeFile("NotoSansCJK-Regular.ttc", ttcFont)

	// Variable font with two SystemFonts presets (same file, different weights/variations).
	vfFont := sfntOf([]string{"OS/2", "fvar", "name"}, map[string][]byte{
		"OS/2": os2Of(400, 5, 0),
		"fvar": fvarOf(axis{"wght", 100, 400, 900}, axis{"wdth", 75, 100, 100}),
		"name": nameTableOf(nameSpec{3, 1, 16, "NType 82"}, nameSpec{3, 1, 1, "NType 82 Regular"}),
	})
	vfPath := writeFile("NType82-VF.ttf", vfFont)

	// Font whose name matches a fonts.xml family (case-insensitively) to test deduplication.
	casualDupPath := writeFile("Casual.ttf", sfntOf([]string{"OS/2", "name"}, map[string][]byte{
		"OS/2": os2Of(400, 5, 0),
		"name": nameTableOf(nameSpec{3, 1, 1, "Casual"}),
	}))

	// Malformed file must log an error without breaking valid fonts.
	badPath := writeFile("corrupt.ttf", []byte("not a font"))

	files := []androidFontFile{
		{Path: goRegPath, TTCIndex: 0, Weight: 400},
		{Path: goBoldPath, TTCIndex: 0, Weight: 700},
		{Path: goItalPath, TTCIndex: 0, Weight: 400, Italic: true},
		// Duplicate entry for Go Regular should deduplicate.
		{Path: goRegPath, TTCIndex: 0, Weight: 400},
		// Directory-scan style (Weight 0) reads weight (600) and italic (true) from OS/2.
		{Path: goBoldItalPath, TTCIndex: -1},
		{Path: goMonoPath, TTCIndex: 0, Weight: 400},
		// Directory-scan style on .ttc expands both faces.
		{Path: ttcPath, TTCIndex: -1},
		// Variable font with two presets from SystemFonts.
		{Path: vfPath, TTCIndex: 0, Weight: 400, Variations: "'wght' 400, 'wdth' 100"},
		{Path: vfPath, TTCIndex: 0, Weight: 700, Variations: "'wght' 700, 'wdth' 100"},
		{Path: casualDupPath, TTCIndex: 0, Weight: 400},
		{Path: badPath, TTCIndex: 0, Weight: 400},
	}

	var logs []string
	logf := func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }

	families, faces := discoverAndroidSystemFonts(files, logf)
	if len(logs) != 1 || !strings.Contains(logs[0], badPath) {
		t.Errorf("logs = %v, want one error mentioning %s", logs, badPath)
	}

	wantFamilies := []string{"Casual", "Go", "Go Mono", "Noto Sans CJK JP", "Noto Sans CJK SC", "NType 82"}
	if !slices.Equal(families, wantFamilies) {
		t.Errorf("families = %v, want %v", families, wantFamilies)
	}

	// Verify "Go" grouped all four distinct faces (400 regular, 400 italic, 500 medium, 700 bold).
	var goFaces []androidSystemFontFace
	var ntypeFaces []androidSystemFontFace
	var scFaces []androidSystemFontFace
	for _, f := range faces {
		switch f.Family {
		case "Go":
			goFaces = append(goFaces, f)
		case "NType 82":
			ntypeFaces = append(ntypeFaces, f)
		case "Noto Sans CJK SC":
			scFaces = append(scFaces, f)
		}
	}
	if len(goFaces) != 4 {
		t.Fatalf("Go faces = %+v, want 4 distinct faces", goFaces)
	}
	if goFaces[0].Weight != 400 || goFaces[0].Italic ||
		goFaces[1].Weight != 400 || !goFaces[1].Italic ||
		goFaces[2].Weight != 600 || !goFaces[2].Italic ||
		goFaces[3].Weight != 700 || goFaces[3].Italic {
		t.Errorf("Go faces weights/italics = %+v", goFaces)
	}
	if len(ntypeFaces) != 2 || ntypeFaces[0].WghtMin != 100 || ntypeFaces[0].WghtMax != 900 || ntypeFaces[1].Weight != 700 {
		t.Errorf("NType 82 faces = %+v", ntypeFaces)
	}
	if len(scFaces) != 1 || scFaces[0].TTCIndex != 1 {
		t.Errorf("Noto Sans CJK SC faces = %+v", scFaces)
	}

	// Merge with fonts.xml: "casual" from fonts.xml deduplicates "Casual" from files.
	xmlPath := writeFile("fonts.xml", []byte(sampleAndroidFontsXML))
	var reg androidFontRegistry
	var registered []androidSystemFontFace
	got := androidSystemFamilies(
		[]string{xmlPath},
		&reg,
		func() ([]androidFontFile, bool) { return files, true },
		func(in []androidSystemFontFace) bool {
			registered = append(registered, in...)
			return true
		},
		func(names []string) ([]string, []bool, bool) {
			// Register must happen before check so file-backed families resolve.
			if len(registered) == 0 {
				t.Error("check called before RegisterSystemFonts")
			}
			mono := make([]bool, len(names))
			for i, n := range names {
				mono[i] = n == "monospace" || n == "serif-monospace" || n == "Go Mono"
			}
			return names, mono, true
		},
		func(string, ...any) {},
	)

	var gotNames []string
	gotMono := map[string]bool{}
	for _, f := range got {
		gotNames = append(gotNames, f.Name)
		gotMono[f.Name] = f.Monospaced
	}
	// fonts.xml families stay first, followed by new file-backed families, without duplicating "casual"/"Casual".
	wantMerged := []string{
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
		"Go",
		"Go Mono",
		"Noto Sans CJK JP",
		"Noto Sans CJK SC",
		"NType 82",
	}
	if !slices.Equal(gotNames, wantMerged) {
		t.Errorf("merged names = %v, want %v", gotNames, wantMerged)
	}
	if !gotMono["Go Mono"] || !gotMono["monospace"] || gotMono["NType 82"] {
		t.Errorf("monospaced flags = %v", gotMono)
	}

	// Missing fonts.xml still lists discovered file-backed families.
	var noXMLReg androidFontRegistry
	gotNoXML := androidSystemFamilies(
		[]string{filepath.Join(dir, "missing.xml")},
		&noXMLReg,
		func() ([]androidFontFile, bool) { return files, true },
		func([]androidSystemFontFace) bool { return true },
		func(names []string) ([]string, []bool, bool) { return names, make([]bool, len(names)), true },
		func(string, ...any) {},
	)
	if len(gotNoXML) != len(wantFamilies) {
		t.Errorf("missing fonts.xml returned %+v, want %v", gotNoXML, wantFamilies)
	}
}

func TestAndroidFontRegistryLazyAndFilter(t *testing.T) {
	registered := []string{"Brand"}
	xmlFamilies := []string{"sans-serif", "sans-serif-condensed", "cursive", "casual", "serif-monospace"}
	for _, tc := range []struct {
		family string
		want   bool
	}{
		{"", false},
		{"sans-serif", false},
		{"system-ui, sans-serif", false},
		{"'ui-monospace', monospace", false},
		{"Brand, sans-serif", false},
		{"brand, sans-serif", false},
		{"BRAND", false},
		{"sans-serif-condensed", false},
		{"Sans-Serif-Condensed, sans-serif", false},
		{"cursive", false},
		{"casual", false},
		{"serif-monospace", false},
		{"Ndot 55", true},
		{"Inter, sans-serif", true},
		{"Missing, 'NType 82'", true},
		{"sans-serif-condensed, Ndot 55", true},
	} {
		if got := needsAndroidSystemFonts(tc.family, registered, xmlFamilies); got != tc.want {
			t.Errorf("needsAndroidSystemFonts(%q) = %v, want %v", tc.family, got, tc.want)
		}
	}

	dir := t.TempDir()
	xmlPath := filepath.Join(dir, "fonts.xml")
	if err := os.WriteFile(xmlPath, []byte(sampleAndroidFontsXML), 0o644); err != nil {
		t.Fatal(err)
	}
	goRegPath := filepath.Join(dir, "Go-Regular.ttf")
	if err := os.WriteFile(goRegPath, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}

	var reg androidFontRegistry
	listCalls, registerCalls := 0, 0
	hostReady := false
	listFiles := func() ([]androidFontFile, bool) {
		listCalls++
		if !hostReady {
			return nil, false
		}
		return []androidFontFile{{Path: goRegPath, TTCIndex: 0, Weight: 400}}, true
	}
	register := func([]androidSystemFontFace) bool {
		registerCalls++
		return true
	}

	// Default, generic, differently-cased registered, and fonts.xml families do not trigger discovery.
	reg.ensureFor("", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	reg.ensureFor("system-ui, Brand", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	reg.ensureFor("brand, BRAND", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	reg.ensureFor("sans-serif-condensed", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	// Removing fonts.xml proves it was read once and cached on the registry.
	if err := os.Remove(xmlPath); err != nil {
		t.Fatal(err)
	}
	reg.ensureFor("cursive, casual, serif-monospace", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	if listCalls != 0 || registerCalls != 0 {
		t.Fatalf("generic/registered/fonts.xml triggered discovery: list=%d register=%d", listCalls, registerCalls)
	}

	// Unknown family triggers discovery; host unavailable retries later instead of caching failure.
	reg.ensureFor("Go", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	if listCalls != 1 || registerCalls != 0 {
		t.Fatalf("while unavailable: list=%d register=%d", listCalls, registerCalls)
	}

	// Once host is ready, syncs once and caches.
	hostReady = true
	reg.ensureFor("Go", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	reg.ensureFor("Ndot 55", registered, []string{xmlPath}, listFiles, register, func(string, ...any) {})
	if listCalls != 2 || registerCalls != 1 {
		t.Fatalf("after ready: list=%d register=%d, want 2, 1", listCalls, registerCalls)
	}
}

func TestDiscoverAndroidSystemFontsCanonicalNameDeterministic(t *testing.T) {
	dir := t.TempDir()
	writeFont := func(filename, family string, weight int, italic bool) string {
		var fsSel uint16
		if italic {
			fsSel = 1
		}
		data := sfntOf([]string{"OS/2", "name"}, map[string][]byte{
			"OS/2": os2Of(uint16(weight), 5, fsSel),
			"name": nameTableOf(nameSpec{3, 1, 16, family}, nameSpec{3, 1, 1, family}),
		})
		p := filepath.Join(dir, filename)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Weight 400 upright beats weight 700 upright regardless of enumeration order.
	interBold := androidFontFile{Path: writeFont("Inter-Bold.ttf", "INTER", 700, false), TTCIndex: 0, Weight: 700}
	interReg := androidFontFile{Path: writeFont("Inter-Regular.ttf", "Inter", 400, false), TTCIndex: 0, Weight: 400}

	// Upright beats italic even when italic is at weight 400.
	slantItal := androidFontFile{Path: writeFont("Slant-Italic.ttf", "SLANT", 400, true), TTCIndex: 0, Weight: 400, Italic: true}
	slantMed := androidFontFile{Path: writeFont("Slant-Medium.ttf", "Slant", 500, false), TTCIndex: 0, Weight: 500}

	// Equidistant weights (300 vs 500 upright) break ties stably.
	equiLight := androidFontFile{Path: writeFont("Equi-Light.ttf", "Equi", 300, false), TTCIndex: 0, Weight: 300}
	equiMed := androidFontFile{Path: writeFont("Equi-Medium.ttf", "EQUI", 500, false), TTCIndex: 0, Weight: 500}

	// Identical weight and slant break ties stably.
	sameA := androidFontFile{Path: writeFont("Same-A.ttf", "Same", 400, false), TTCIndex: 0, Weight: 400}
	sameB := androidFontFile{Path: writeFont("Same-B.ttf", "SAME", 400, false), TTCIndex: 0, Weight: 400}

	order1 := []androidFontFile{interBold, interReg, slantItal, slantMed, equiMed, equiLight, sameB, sameA}
	order2 := []androidFontFile{interReg, interBold, slantMed, slantItal, equiLight, equiMed, sameA, sameB}

	fams1, faces1 := discoverAndroidSystemFonts(order1, func(string, ...any) {})
	fams2, faces2 := discoverAndroidSystemFonts(order2, func(string, ...any) {})

	wantFamilies := []string{"Equi", "Inter", "Same", "Slant"}
	if !slices.Equal(fams1, wantFamilies) {
		t.Errorf("order1 families = %v, want %v", fams1, wantFamilies)
	}
	if !slices.Equal(fams2, wantFamilies) {
		t.Errorf("order2 families = %v, want %v", fams2, wantFamilies)
	}
	if !slices.Equal(faces1, faces2) {
		t.Errorf("faces differ between orders:\norder1 = %+v\norder2 = %+v", faces1, faces2)
	}
}
