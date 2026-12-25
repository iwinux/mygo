package text

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"strings"
)

// androidFontFiles are Android's system and OEM font configuration files.
var androidFontFiles = []string{
	"/system/etc/fonts.xml",
	"/product/etc/fonts_customization.xml",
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

// androidSystemFamilies reads Android's named system families from paths and
// asks check which ones the host resolves and whether each is monospaced.
func androidSystemFamilies(paths []string, check func([]string) ([]string, []bool, bool), logf func(string, ...any)) []FontFamily {
	names := readAndroidFontFamilies(paths, logf)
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
