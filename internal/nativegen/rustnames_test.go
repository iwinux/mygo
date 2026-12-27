package nativegen

import (
	"slices"
	"strings"
	"testing"
)

func TestRustSnake(t *testing.T) {
	for in, want := range map[string]string{
		"DetectLanguage": "detect_language", "URLFor": "url_for", "ID": "id", "X": "x",
		"IDs": "ids", "URL": "url", "URLs": "urls", "HTTPServer": "http_server",
		"URLsFor": "urls_for", "NewIDs": "new_ids", "UserIDsAndURLs": "user_ids_and_urls",
		"TagIDs2": "tag_ids2", "Sha256Hash": "sha256_hash", "HTTP2Server": "http2_server",
		"Is": "is", "AsIs": "as_is", "TagIDsomething": "tag_i_dsomething", "already": "already",
		"Foo_Bar": "foo_bar",
	} {
		if got := snake(in); got != want {
			t.Errorf("snake(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRustVariantNames(t *testing.T) {
	for _, c := range []struct {
		cases []string
		want  string
		why   string
	}{
		{[]string{"SortEdited", "SortCreated", "SortTitle"}, "Edited Created Title", "the type is SortBy: the shared word is Sort"},
		{[]string{"SyncNotConnected", "SyncSynced", "SyncSyncing"}, "NotConnected Synced Syncing", "words, not letters: Syn is not dropped"},
		{[]string{"ConnectFailureUnreachable", "ConnectFailureRejected"}, "Unreachable Rejected", "two words go"},
		{[]string{"NoteLive", "NoteTrashed", "NoteMissing"}, "Live Trashed Missing", "the type is NoteState"},
		{[]string{"OneOnly"}, "OneOnly", "one constant has nothing to share its words with"},
		{[]string{"Red", "Blue"}, "Red Blue", "nothing shared"},
		{[]string{"StepRun", "StepRunNow"}, "Run RunNow", "a constant keeps a word: Run is not dropped from StepRun"},
		{[]string{"Sync", "SyncNow"}, "Sync SyncNow", "the first is all shared words"},
		{[]string{"GroupHTTPServer", "GroupHTTPClient", "GroupIDs"}, "HTTPServer HTTPClient IDs", "IDs has no HTTP"},
		{[]string{"GroupHTTPServer", "GroupHTTPClient"}, "Server Client", "an acronym is one word and goes with the others"},
		{[]string{"ModeSelf", "ModeOther"}, "ModeSelf ModeOther", "Self is no variant: fewer words go"},
		{[]string{"SelfA", "SelfB"}, "A B", "Self is dropped whole"},
		{[]string{"Self"}, "Self_", "a constant Self, which Go allows, is escaped"},
		{[]string{"Self", "Other"}, "Self_ Other", "the same, with nothing shared"},
		{[]string{"Mode_A", "Mode_B"}, "Mode_A Mode_B", "an underscore does not split a word"},
		{[]string{"ModeX1", "ModeX2"}, "X1 X2", "digits stay with the word before"},
	} {
		e := &Enum{Name: "E"}
		for _, n := range c.cases {
			e.Cases = append(e.Cases, &EnumCase{Name: n})
		}
		got := variantNames(e)
		if strings.Join(got, " ") != c.want {
			t.Errorf("%v: %v, want %s (%s)", c.cases, got, c.want, c.why)
		}
		seen := map[string]bool{}
		for _, n := range got {
			if seen[n] || !isVariant(n) {
				t.Errorf("%v: %v has a name that is repeated or not a variant", c.cases, got)
			}
			seen[n] = true
		}
	}
	for _, s := range []string{"", "Self", "1st", "9"} {
		if isVariant(s) {
			t.Errorf("isVariant(%q)", s)
		}
	}
	if !isVariant("Edited") || !isVariant("_X") {
		t.Error("isVariant of a name")
	}
}

// TestRustNames checks the Rust of a module with acronyms and constants
// that carry their type's words, and that the values and the order of
// fields, which is what crosses to Go, are what Go declares.
func TestRustNames(t *testing.T) {
	m, err := Load("testdata/names")
	if err != nil {
		t.Fatal(err)
	}
	src, err := GenerateRust(m)
	if err != nil {
		t.Fatal(err)
	}
	rs := string(src)
	for _, want := range []string{
		"pub ids: Vec<String>,", "pub url: String,", "pub http_server: String,", "pub id: String,", "pub urls_for: Vec<String>,",
		"SortBy::Edited => \"edited\",", "\"created\" => Some(SortBy::Created),",
		"SyncStatusKind::NotConnected => \"not_connected\",", "\"syncing\" => Some(SyncStatusKind::Syncing),",
		"Mode::ModeSelf => \"self\",", "One::OneOnly => \"only\",", "Level::Low => 1,", "1 => Some(Level::Low),",
		"Step::RunNow => \"run_now\",", "Plain::Red => \"red\",", "Group::IDs => \"c\",", "Group::HTTPServer => \"a\",",
	} {
		if !strings.Contains(rs, want) {
			t.Errorf("the Rust lacks %q", want)
		}
	}
	for _, not := range []string{"i_ds", "SortEdited", "::SyncNotConnected", "LevelLow", "StepRun,", "GroupIDs"} {
		if strings.Contains(rs, not) {
			t.Errorf("the Rust has %q", not)
		}
	}
	// The fields cross in the order Go declares them.
	_, enc, ok := strings.Cut(rs, "fn enc_TagCount(")
	if !ok {
		t.Fatal("no enc_TagCount")
	}
	enc, _, _ = strings.Cut(enc, "\n}\n")
	var at []int
	for _, f := range []string{"&v.ids)", "&v.url)", "&v.http_server)", "&v.id)", "&v.urls_for)", "&v.tags "} {
		at = append(at, strings.Index(enc, f))
	}
	if slices.Contains(at, -1) || !slices.IsSorted(at) {
		t.Errorf("TagCount's fields are written at %v:\n%s", at, enc)
	}
	// The other languages name from Go, not from the Rust names.
	if swift := string(GenerateSwift(m)); !strings.Contains(swift, "case sortEdited") {
		t.Errorf("the Swift's names changed:\n%s", swift)
	}
}
