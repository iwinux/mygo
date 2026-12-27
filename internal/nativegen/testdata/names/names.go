// Package names has the names whose Rust spelling the generator decides:
// acronyms in fields, and constants that carry their type's words.
package names

// A takes and returns what has such names.
//
//mygo:native
type A interface {
	Counts() ([]TagCount, error)
	Sort(by SortBy, state SyncStatusKind) (Edge, error)
	Misc(m Mode, o One, l Level, s Step, p Plain, g Group) error
}

// TagCount has acronyms in its field names.
type TagCount struct {
	IDs        []string
	URL        string
	HTTPServer string
	ID         string
	URLsFor    []string
	Tags       int
}

// SortBy orders notes: its constants start with Sort, not with SortBy.
type SortBy string

const (
	SortEdited  SortBy = "edited"
	SortCreated SortBy = "created"
	SortTitle   SortBy = "title"
)

// SyncStatusKind shares only the word Sync among SyncSynced, SyncSyncing
// and SyncNotConnected, not the letters Sync of the first two.
type SyncStatusKind string

const (
	SyncNotConnected SyncStatusKind = "not_connected"
	SyncSynced       SyncStatusKind = "synced"
	SyncSyncing      SyncStatusKind = "syncing"
)

// Edge is a struct of enums.
type Edge struct {
	By    SortBy
	State SyncStatusKind
}

// Mode has a constant that, without its prefix, is Self, which no Rust
// enum has as a variant.
type Mode string

const (
	ModeSelf  Mode = "self"
	ModeOther Mode = "other"
)

// One has a single constant, which keeps its name.
type One string

const OneOnly One = "only"

// Level is an integer enum.
type Level int

const (
	LevelLow Level = iota + 1
	LevelHigh
)

// Step has a constant that is only the words the others share and more.
type Step string

const (
	StepRun    Step = "run"
	StepRunNow Step = "run_now"
)

// Plain has constants with nothing in common.
type Plain string

const (
	Red  Plain = "red"
	Blue Plain = "blue"
)

// Group's constants share Group; HTTPServer and HTTPClient also share HTTP,
// but IDs does not.
type Group string

const (
	GroupHTTPServer Group = "a"
	GroupHTTPClient Group = "b"
	GroupIDs        Group = "c"
)
