package text

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// androidFontFiles are Android's system and OEM font configuration files.
var androidFontFiles = []string{
	"/system/etc/fonts.xml",
	"/product/etc/fonts_customization.xml",
}

const (
	otNameIDFamily            tables.NameID = 1
	otNameIDTypographicFamily tables.NameID = 16

	otTagName = opentype.Tag('n')<<24 | opentype.Tag('a')<<16 | opentype.Tag('m')<<8 | opentype.Tag('e')
	otTagOS2  = opentype.Tag('O')<<24 | opentype.Tag('S')<<16 | opentype.Tag('/')<<8 | opentype.Tag('2')
	otTagHead = opentype.Tag('h')<<24 | opentype.Tag('e')<<16 | opentype.Tag('a')<<8 | opentype.Tag('d')
	otTagFvar = opentype.Tag('f')<<24 | opentype.Tag('v')<<16 | opentype.Tag('a')<<8 | opentype.Tag('r')
)

// androidFontFile is a system font entry reported by the Android host: from
// SystemFonts.getAvailableFonts() on API 29+, or a font file found under the
// system font directories on older versions.
type androidFontFile struct {
	Path       string
	TTCIndex   int // >= 0 for a single face; -1 to inspect every face in the file
	Weight     int // 1..1000 from FontStyle.weight, or 0 when unknown
	Italic     bool
	Variations string
}

// androidSystemFontFace is one font face belonging to a discovered system
// family, ready to register with Android's Text host.
type androidSystemFontFace struct {
	Family     string
	Path       string
	TTCIndex   int
	Weight     int
	Italic     bool
	Variations string
	WghtMin    int
	WghtMax    int
}

type openTypeFace struct {
	ttcIndex int
	family   string
	weight   int
	italic   bool
	wghtMin  int
	wghtMax  int
}

// parseAndroidFontFamilies parses the named <family> entries of an Android
// fonts.xml or fonts_customization.xml file, skipping unnamed fallback
// families and <alias> entries, each once in document order.
func parseAndroidFontFamilies(data []byte) ([]string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	seen := map[string]bool{}
	depth := 0
	sawRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				sawRoot = true
			} else if depth == 1 && t.Name.Local == "family" {
				var name, customType string
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "name":
						name = strings.TrimSpace(a.Value)
					case "customizationType":
						customType = strings.TrimSpace(a.Value)
					}
				}
				if name != "" && (customType == "" || customType == "new-named-family") {
					key := strings.ToLower(name)
					if !seen[key] {
						seen[key] = true
						out = append(out, name)
					}
				}
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return nil, errors.New("unexpected character data outside root element")
			}
		}
	}
	if !sawRoot {
		return nil, errors.New("missing root element")
	}
	return out, nil
}

// readAndroidFontFamilies reads named system families from each existing XML
// file in paths, skipping missing files and logging errors from unreadable or
// malformed files, returning each family once across all files.
func readAndroidFontFamilies(paths []string, logf func(string, ...any)) []string {
	var out []string
	seen := map[string]bool{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				logf("mygo: reading %s: %v", path, err)
			}
			continue
		}
		names, err := parseAndroidFontFamilies(data)
		if err != nil {
			logf("mygo: parsing %s: %v", path, err)
			continue
		}
		for _, name := range names {
			key := strings.ToLower(name)
			if !seen[key] {
				seen[key] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// readOpenTypeFaces reads family names (typographic family nameID 16, else
// family nameID 1), weight, italic, and variable 'wght' axis bounds from an
// OpenType/TrueType font or collection (.ttc/.otc). When all is true, every
// face in the file is inspected; otherwise only the face indices in indices.
func readOpenTypeFaces(r opentype.Resource, indices []int, all bool) ([]openTypeFace, error) {
	loaders, err := opentype.NewLoaders(r)
	if err != nil {
		return nil, err
	}
	var want []int
	if all {
		want = make([]int, len(loaders))
		for i := range loaders {
			want[i] = i
		}
	} else {
		for _, idx := range indices {
			if idx >= 0 && idx < len(loaders) {
				want = append(want, idx)
			}
		}
	}
	var (
		out []openTypeFace
		buf []byte
	)
	for _, idx := range want {
		ld := loaders[idx]
		rawName, err := ld.RawTableTo(otTagName, buf)
		if err != nil {
			continue
		}
		buf = rawName
		names, _, err := tables.ParseName(rawName)
		if err != nil {
			continue
		}
		family := strings.TrimSpace(names.Name(otNameIDTypographicFamily))
		if family == "" {
			family = strings.TrimSpace(names.Name(otNameIDFamily))
		}
		if family == "" {
			continue
		}

		weight := 400
		italic := false
		hasOS2 := false
		if rawOS2, err := ld.RawTableTo(otTagOS2, buf); err == nil {
			buf = rawOS2
			if os2, _, err := tables.ParseOs2(rawOS2); err == nil {
				hasOS2 = true
				if w := int(os2.USWeightClass); w >= 1 && w <= 9 {
					weight = w * 100
				} else if w >= 1 && w <= 1000 {
					weight = w
				}
				if os2.FsSelection&1 != 0 || os2.FsSelection&(1<<9) != 0 {
					italic = true
				}
			}
		}
		if rawHead, err := ld.RawTableTo(otTagHead, buf); err == nil {
			buf = rawHead
			if head, _, err := tables.ParseHead(rawHead); err == nil {
				if head.MacStyle&2 != 0 {
					italic = true
				}
				if !hasOS2 && head.MacStyle&1 != 0 {
					weight = 700
				}
			}
		}

		var wghtMin, wghtMax int
		if rawFvar, err := ld.RawTableTo(otTagFvar, buf); err == nil {
			buf = rawFvar
			wghtMin, wghtMax = fvarWeightRange(rawFvar)
		}

		out = append(out, openTypeFace{
			ttcIndex: idx,
			family:   family,
			weight:   weight,
			italic:   italic,
			wghtMin:  wghtMin,
			wghtMax:  wghtMax,
		})
	}
	return out, nil
}

// fvarWeightRange returns the rounded [min, max] bounds of the 'wght' axis
// from a raw OpenType fvar table, or (0, 0) if absent or degenerate.
func fvarWeightRange(fvar []byte) (minW, maxW int) {
	if len(fvar) < 16 || sfntU16(fvar, 0) != 1 {
		return 0, 0
	}
	axes, count, size := int(sfntU16(fvar, 4)), int(sfntU16(fvar, 8)), int(sfntU16(fvar, 10))
	if size < 20 {
		return 0, 0
	}
	for i := range count {
		a := sfntSub(fvar, axes+i*size, 20)
		if a == nil {
			break
		}
		if string(a[:4]) != "wght" {
			continue
		}
		lo, def, hi := sfntFixed(a[4:]), sfntFixed(a[8:]), sfntFixed(a[12:])
		if lo > def || def > hi {
			continue
		}
		lo = min(max(lo, 1), 1000)
		hi = min(max(hi, 1), 1000)
		loInt, hiInt := int(math.Round(lo)), int(math.Round(hi))
		if loInt < hiInt {
			return loInt, hiInt
		}
	}
	return 0, 0
}

// discoverAndroidSystemFonts opens each unique font file once, reads its
// OpenType family names and style metadata, groups faces by family, and
// returns the unique family names and deduplicated faces in deterministic order.
func discoverAndroidSystemFonts(files []androidFontFile, logf func(string, ...any)) ([]string, []androidSystemFontFace) {
	type pathReq struct {
		all     bool
		indices []int
		seen    map[int]bool
	}
	reqs := make(map[string]*pathReq, len(files))
	var paths []string
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		req, ok := reqs[f.Path]
		if !ok {
			req = &pathReq{seen: map[int]bool{}}
			reqs[f.Path] = req
			paths = append(paths, f.Path)
		}
		if f.TTCIndex < 0 {
			req.all = true
		} else if !req.seen[f.TTCIndex] {
			req.seen[f.TTCIndex] = true
			req.indices = append(req.indices, f.TTCIndex)
		}
	}

	byPathIndex := make(map[string]map[int]openTypeFace, len(paths))
	allByPath := make(map[string][]openTypeFace)
	for _, path := range paths {
		req := reqs[path]
		f, err := os.Open(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				logf("mygo: opening font %s: %v", path, err)
			}
			continue
		}
		parsed, err := readOpenTypeFaces(f, req.indices, req.all)
		_ = f.Close()
		if err != nil {
			logf("mygo: reading font %s: %v", path, err)
			continue
		}
		idxMap := make(map[int]openTypeFace, len(parsed))
		for _, pf := range parsed {
			idxMap[pf.ttcIndex] = pf
		}
		byPathIndex[path] = idxMap
		if req.all {
			allByPath[path] = parsed
		}
	}

	type faceKey struct {
		familyLower string
		path        string
		ttcIndex    int
		weight      int
		italic      bool
		variations  string
	}
	seenFace := map[faceKey]bool{}
	var faces []androidSystemFontFace
	addFace := func(f androidFontFile, ot openTypeFace) {
		lower := strings.ToLower(ot.family)
		weight := ot.weight
		italic := ot.italic
		if f.Weight > 0 {
			weight = f.Weight
			italic = f.Italic
		}
		key := faceKey{
			familyLower: lower,
			path:        f.Path,
			ttcIndex:    ot.ttcIndex,
			weight:      weight,
			italic:      italic,
			variations:  f.Variations,
		}
		if seenFace[key] {
			return
		}
		seenFace[key] = true
		faces = append(faces, androidSystemFontFace{
			Family:     ot.family,
			Path:       f.Path,
			TTCIndex:   ot.ttcIndex,
			Weight:     weight,
			Italic:     italic,
			Variations: f.Variations,
			WghtMin:    ot.wghtMin,
			WghtMax:    ot.wghtMax,
		})
	}

	for _, f := range files {
		if f.Path == "" {
			continue
		}
		if f.TTCIndex < 0 {
			for _, ot := range allByPath[f.Path] {
				addFace(f, ot)
			}
			continue
		}
		if ot, ok := byPathIndex[f.Path][f.TTCIndex]; ok {
			addFace(f, ot)
		}
	}

	// Pick each family's canonical display name deterministically from the
	// face nearest weight 400 and upright, falling back to a stable order.
	bestFace := make(map[string]androidSystemFontFace)
	for _, face := range faces {
		lower := strings.ToLower(face.Family)
		if cur, ok := bestFace[lower]; !ok || compareCanonicalFace(face, cur) < 0 {
			bestFace[lower] = face
		}
	}
	families := make([]string, 0, len(bestFace))
	for _, face := range bestFace {
		families = append(families, face.Family)
	}
	for i := range faces {
		faces[i].Family = bestFace[strings.ToLower(faces[i].Family)].Family
	}

	slices.SortFunc(families, func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
	})
	slices.SortFunc(faces, func(a, b androidSystemFontFace) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Family), strings.ToLower(b.Family)),
			cmp.Compare(a.Weight, b.Weight),
			boolCompare(a.Italic, b.Italic),
			cmp.Compare(a.TTCIndex, b.TTCIndex),
			strings.Compare(a.Path, b.Path),
			strings.Compare(a.Variations, b.Variations),
		)
	})
	return families, faces
}

func compareCanonicalFace(a, b androidSystemFontFace) int {
	return cmp.Or(
		boolCompare(a.Italic, b.Italic),
		cmp.Compare(absInt(a.Weight-400), absInt(b.Weight-400)),
		cmp.Compare(a.Weight, b.Weight),
		cmp.Compare(a.TTCIndex, b.TTCIndex),
		strings.Compare(a.Path, b.Path),
		strings.Compare(a.Variations, b.Variations),
		strings.Compare(a.Family, b.Family),
	)
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func boolCompare(a, b bool) int {
	switch {
	case !a && b:
		return -1
	case a && !b:
		return 1
	default:
		return 0
	}
}

// mergeAndroidFontFamilies merges fonts.xml named families with OpenType
// families discovered from installed font files, keeping fonts.xml names
// first and deduplicating case-insensitively.
func mergeAndroidFontFamilies(xmlNames, fileFamilies []string) []string {
	out := make([]string, 0, len(xmlNames)+len(fileFamilies))
	seen := make(map[string]bool, len(xmlNames)+len(fileFamilies))
	add := func(names []string) {
		for _, n := range names {
			n = strings.TrimSpace(n)
			if n == "" {
				continue
			}
			key := strings.ToLower(n)
			if !seen[key] {
				seen[key] = true
				out = append(out, n)
			}
		}
	}
	add(xmlNames)
	add(fileFamilies)
	return out
}

func containsFold(list []string, target string) bool {
	return slices.ContainsFunc(list, func(s string) bool {
		return strings.EqualFold(s, target)
	})
}

// needsAndroidSystemFonts reports whether a CSS-like family list mentions any
// family that is neither a built-in generic, an app-registered family, nor a
// fonts.xml named family, and therefore may need file-backed system fonts
// registered with the host.
func needsAndroidSystemFonts(families string, registered, xmlFamilies []string) bool {
	for raw := range strings.SplitSeq(families, ",") {
		f := strings.Trim(strings.TrimSpace(raw), `"'`)
		if f == "" {
			continue
		}
		switch strings.ToLower(f) {
		case "system-ui", "ui-sans-serif", "-apple-system", "ui-serif", "ui-monospace", "sans-serif", "serif", "monospace":
			continue
		}
		if containsFold(registered, f) || containsFold(xmlFamilies, f) {
			continue
		}
		return true
	}
	return false
}

// androidFontRegistry lazily discovers installed Android system font files
// once per process and registers them with the Android host.
type androidFontRegistry struct {
	done     atomic.Bool
	mu       sync.Mutex
	families []string
	xmlOnce  sync.Once
	xmlNames []string
}

func (r *androidFontRegistry) xmlFamilies(paths []string, logf func(string, ...any)) []string {
	r.xmlOnce.Do(func() {
		r.xmlNames = readAndroidFontFamilies(paths, logf)
	})
	return r.xmlNames
}

func (r *androidFontRegistry) sync(
	listFiles func() ([]androidFontFile, bool),
	register func([]androidSystemFontFace) bool,
	logf func(string, ...any),
) ([]string, bool) {
	if r.done.Load() {
		r.mu.Lock()
		fams := r.families
		r.mu.Unlock()
		return fams, true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done.Load() {
		return r.families, true
	}
	files, ok := listFiles()
	if !ok {
		return nil, false
	}
	families, faces := discoverAndroidSystemFonts(files, logf)
	if len(faces) > 0 && !register(faces) {
		return nil, false
	}
	r.families = families
	r.done.Store(true)
	return r.families, true
}

func (r *androidFontRegistry) ensureFor(
	family string,
	registered []string,
	xmlPaths []string,
	listFiles func() ([]androidFontFile, bool),
	register func([]androidSystemFontFace) bool,
	logf func(string, ...any),
) {
	if r.done.Load() || !needsAndroidSystemFonts(family, registered, nil) {
		return
	}
	if !needsAndroidSystemFonts(family, registered, r.xmlFamilies(xmlPaths, logf)) {
		return
	}
	r.sync(listFiles, register, logf)
}

// androidSystemFamilies reads Android's named system families from XML paths,
// discovers all installed system font files and registers their faces with
// the host, merges both sets without duplicates, and asks check which ones
// the host resolves and whether each is monospaced.
func androidSystemFamilies(
	paths []string,
	reg *androidFontRegistry,
	listFiles func() ([]androidFontFile, bool),
	register func([]androidSystemFontFace) bool,
	check func([]string) ([]string, []bool, bool),
	logf func(string, ...any),
) []FontFamily {
	var xmlNames []string
	if reg != nil {
		xmlNames = reg.xmlFamilies(paths, logf)
	} else {
		xmlNames = readAndroidFontFamilies(paths, logf)
	}
	var fileFamilies []string
	if reg != nil && listFiles != nil && register != nil {
		fileFamilies, _ = reg.sync(listFiles, register, logf)
	}
	names := mergeAndroidFontFamilies(xmlNames, fileFamilies)
	if len(names) == 0 {
		return nil
	}
	resolved, mono, ok := check(names)
	if !ok {
		return nil
	}
	n := min(len(resolved), len(mono))
	out := make([]FontFamily, 0, n)
	for i := range n {
		if resolved[i] != "" {
			out = append(out, FontFamily{Name: resolved[i], Monospaced: mono[i]})
		}
	}
	return out
}
