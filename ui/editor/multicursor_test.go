package editor

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func caretPositions(ct *editorTest) [][2]int {
	sels := ct.st.Selections()
	out := make([][2]int, len(sels))
	snap := ct.st.Buffer.Snapshot()
	for i, s := range sels {
		line := snap.LineOf(s.Head)
		col := utf8.RuneCountInString(snap.Line(line)[:s.Head-snap.LineStart(line)])
		out[i] = [2]int{line, col}
	}
	return out
}

func TestAddCursorFollowsLogicalLinesWithSoftWrap(t *testing.T) {
	long := strings.Repeat("abcdefghij", 18) // 180 chars, wraps across >= 3 rows at WrapColumn 40

	t.Run("long wrapped line between short ones", func(t *testing.T) {
		text := "short first\n" + long + "\nshort last"
		ct := newEditorTest(t, "", text)
		ct.st.SoftWrap = true
		ct.st.WrapColumn = 40
		ct.tt.Frame()

		rows := ct.st.ed.view.line(1).rows
		if len(rows) < 3 {
			t.Fatalf("line 1 did not wrap into at least 3 rows: got %d", len(rows))
		}

		// Adding below from line 0 steps line 0 -> line 1 -> line 2, never onto wrapped rows of line 1.
		ct.st.Select(ct.st.Buffer.Offset(Pos{Line: 0, Col: 5}), ct.st.Buffer.Offset(Pos{Line: 0, Col: 5}))
		ct.tt.Frame()
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 5}, {1, 5}}; !slices.Equal(got, want) {
			t.Fatalf("after first AddCursorBelow: %v, want %v", got, want)
		}
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 5}, {1, 5}, {2, 5}}; !slices.Equal(got, want) {
			t.Fatalf("after second AddCursorBelow: %v, want %v", got, want)
		}
		// No line below line 2: refuses.
		if ct.st.Run(AddCursorBelow) {
			t.Fatal("AddCursorBelow succeeded past the last line")
		}
		if got, want := caretPositions(ct), [][2]int{{0, 5}, {1, 5}, {2, 5}}; !slices.Equal(got, want) {
			t.Fatalf("after refused AddCursorBelow: %v, want %v", got, want)
		}

		// From a middle wrapped row of line 1, AddCursorBelow lands on line 2 (clamped to its end),
		// not on the next wrapped row of line 1.
		midCol := rows[1].from + 7
		midOff := ct.st.Buffer.Offset(Pos{Line: 1, Col: midCol})
		ct.st.Select(midOff, midOff)
		ct.tt.Frame()
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{1, midCol}, {2, len("short last")}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorBelow from middle row: %v, want %v", got, want)
		}

		// From the same middle wrapped row of line 1, AddCursorAbove lands on line 0 (clamped to its end),
		// not on the first wrapped row of line 1.
		ct.st.Select(midOff, midOff)
		ct.tt.Frame()
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{0, len("short first")}, {1, midCol}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorAbove from middle row: %v, want %v", got, want)
		}
	})

	t.Run("first and last wrapped lines keep character column and respect line boundaries", func(t *testing.T) {
		line0 := strings.Repeat("0123456789", 18)
		line1 := strings.Repeat("abcdefghij", 18)
		line2 := strings.Repeat("ABCDEFGHIJ", 18)
		ct := newEditorTest(t, "", line0+"\n"+line1+"\n"+line2)
		ct.st.SoftWrap = true
		ct.st.WrapColumn = 40
		ct.tt.Frame()

		rows0 := ct.st.ed.view.line(0).rows
		rows2 := ct.st.ed.view.line(2).rows
		if len(rows0) < 3 || len(rows2) < 3 {
			t.Fatalf("first/last lines did not wrap: %d, %d rows", len(rows0), len(rows2))
		}

		// From a middle wrapped row of the first line: AddCursorAbove refuses; AddCursorBelow
		// lands on line 1 at the same character column from the line's start.
		col0 := rows0[1].from + 9
		off0 := ct.st.Buffer.Offset(Pos{Line: 0, Col: col0})
		ct.st.Select(off0, off0)
		ct.tt.Frame()
		if ct.st.Run(AddCursorAbove) {
			t.Fatal("AddCursorAbove succeeded from middle row of first line")
		}
		if got, want := caretPositions(ct), [][2]int{{0, col0}}; !slices.Equal(got, want) {
			t.Fatalf("after refused AddCursorAbove on first line: %v, want %v", got, want)
		}
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, col0}, {1, col0}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorBelow from middle row of first line: %v, want %v", got, want)
		}

		// From a middle wrapped row of the last line: AddCursorBelow refuses; AddCursorAbove
		// lands on line 1 at the same character column from the line's start.
		col2 := rows2[1].from + 11
		off2 := ct.st.Buffer.Offset(Pos{Line: 2, Col: col2})
		ct.st.Select(off2, off2)
		ct.tt.Frame()
		if ct.st.Run(AddCursorBelow) {
			t.Fatal("AddCursorBelow succeeded from middle row of last line")
		}
		if got, want := caretPositions(ct), [][2]int{{2, col2}}; !slices.Equal(got, want) {
			t.Fatalf("after refused AddCursorBelow on last line: %v, want %v", got, want)
		}
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{1, col2}, {2, col2}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorAbove from middle row of last line: %v, want %v", got, want)
		}

		// Arrow Down still moves by wrapped row, unaffected by addCursor.
		ct.st.Select(off0, off0)
		ct.tt.Frame()
		ct.run(MoveDown)
		if got := caretPositions(ct); len(got) != 1 || got[0][0] != 0 || got[0][1] <= col0 {
			t.Fatalf("MoveDown did not stay row-based on wrapped line 0: %v (started at col %d)", got, col0)
		}
	})

	t.Run("short line in between preserves goal column and taking back keeps it", func(t *testing.T) {
		ct := newEditorTest(t, "", "abcdefgh\nab\nabcdefgh\nabcdefgh")
		ct.st.Select(6, 6)
		ct.tt.Frame()
		ct.run(AddCursorBelow)
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 6}, {1, 2}, {2, 6}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorBelow across short line: %v, want %v", got, want)
		}

		// Taking back one caret pops line 2; adding below again must still remember col 6, not 2.
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{0, 6}, {1, 2}}; !slices.Equal(got, want) {
			t.Fatalf("taking back one caret: %v, want %v", got, want)
		}
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 6}, {1, 2}, {2, 6}}; !slices.Equal(got, want) {
			t.Fatalf("re-adding below after take-back: %v, want %v", got, want)
		}

		// Upward across the same short line also preserves col 6.
		off2 := ct.st.Buffer.Offset(Pos{Line: 2, Col: 6})
		ct.st.Select(off2, off2)
		ct.tt.Frame()
		ct.run(AddCursorAbove)
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{0, 6}, {1, 2}, {2, 6}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorAbove across short line: %v, want %v", got, want)
		}
	})

	t.Run("wrapped long lines across a short line keep goal column and handle UTF-8 runes", func(t *testing.T) {
		// Multi-byte runes + wrapped lines.
		l0 := "héllo" + strings.Repeat("w", 90)
		l1 := "日"
		l2 := "日本語ab" + strings.Repeat("z", 90)
		ct := newEditorTest(t, "", l0+"\n"+l1+"\n"+l2)
		ct.st.SoftWrap = true
		ct.st.WrapColumn = 40
		ct.tt.Frame()

		// Place caret at rune column 65 of line 0 (past the first wrapped row, after multi-byte "é").
		off0 := byteOfRuneIn(l0, 65)
		ct.st.Select(off0, off0)
		ct.tt.Frame()
		ct.run(AddCursorBelow)
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 65}, {1, 1}, {2, 65}}; !slices.Equal(got, want) {
			t.Fatalf("wrapped UTF-8 goal column: %v, want %v", got, want)
		}
	})

	t.Run("typing updates the column for later adds while take-back still pops", func(t *testing.T) {
		ct := newEditorTest(t, "", "ab\ncd\nefghij")
		ct.st.Select(0, 0)
		ct.tt.Frame()
		ct.run(AddCursorBelow)
		ct.typ("1234")
		ct.tt.Frame()
		// Both carets are now at col 4; adding below again must place line 2 at col 4, not col 0.
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 4}, {1, 4}, {2, 4}}; !slices.Equal(got, want) {
			t.Fatalf("after typing and AddCursorBelow: %v, want %v", got, want)
		}
		// Taking back removes the line 2 caret, then the line 1 caret.
		ct.run(AddCursorAbove)
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{0, 4}}; !slices.Equal(got, want) {
			t.Fatalf("after taking back both carets: %v, want %v", got, want)
		}
	})

	t.Run("skips folded lines and refuses when only hidden lines remain", func(t *testing.T) {
		ct := newEditorTest(t, "", "line0000\nline1111\nline2222\nline3333")
		ct.st.ed.folds = []fold{{start: 0, end: 2}}
		ct.tt.Frame()

		// Line 1 and line 2 are folded; from line 0 col 5, AddCursorBelow skips to line 3 col 5.
		ct.st.Select(5, 5)
		ct.tt.Frame()
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 5}, {3, 5}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorBelow over fold: %v, want %v", got, want)
		}

		// When the remaining lines at the end are folded away, AddCursorBelow refuses.
		ct.st.ed.folds = []fold{{start: 0, end: 3}}
		ct.st.Select(5, 5)
		ct.tt.Frame()
		if ct.st.Run(AddCursorBelow) {
			t.Fatal("AddCursorBelow succeeded when all lines below were hidden")
		}
		if got, want := caretPositions(ct), [][2]int{{0, 5}}; !slices.Equal(got, want) {
			t.Fatalf("after refused AddCursorBelow over trailing fold: %v, want %v", got, want)
		}
	})

	t.Run("stepping across a stand-in block keeps the column goal", func(t *testing.T) {
		ct := newEditorTest(t, "", "abcdefgh\ntable\nsource\nabcdefgh")
		r := hide(ct.st.Buffer.Offset(Pos{Line: 1}), ct.st.Buffer.Offset(Pos{Line: 3}))
		ct.st.SetReplacements([]Replacement{r})
		ct.st.SetBlocks([]Block{tall(1, false, 80, "Table")})
		ct.st.Select(6, 6)
		ct.settle()

		// Line 0 col 6 -> stand-in at r.Start -> line 3 col 6.
		ct.run(AddCursorBelow)
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 6}, {1, 0}, {3, 6}}; !slices.Equal(got, want) {
			t.Fatalf("AddCursorBelow across stand-in: %v, want %v", got, want)
		}

		// Typing inserts at every caret, including after key events.
		ct.key(0, ui.KeyEscape)
		ct.tt.Frame()
		if len(ct.st.Selections()) != 1 {
			t.Fatalf("Escape did not collapse selections: %+v", ct.st.Selections())
		}
	})
}

func TestAddCursorSnapsToGraphemeBoundary(t *testing.T) {
	cases := []struct {
		name      string
		text      string
		startCol  int
		wantLine1 int // expected rune column on line 1 after snapping
		wantLine2 int // expected rune column on line 2 (carried goalCol)
	}{
		{
			name:      "combining accent",
			text:      "abcdef\ncafe\u0301\nabcdef",
			startCol:  4,
			wantLine1: 3, // before e\u0301, not between e and \u0301
			wantLine2: 4,
		},
		{
			name:      "zwj emoji between base and zwj",
			text:      "abcd\n🧑\u200d🚀x\nabcd",
			startCol:  1,
			wantLine1: 0, // before 🧑\u200d🚀
			wantLine2: 1,
		},
		{
			name:      "zwj emoji between zwj and second emoji",
			text:      "abcd\n🧑\u200d🚀x\nabcd",
			startCol:  2,
			wantLine1: 0, // before 🧑\u200d🚀
			wantLine2: 2,
		},
		{
			name:      "zwj emoji at trailing boundary stays put",
			text:      "abcd\n🧑\u200d🚀x\nabcd",
			startCol:  3,
			wantLine1: 3, // after 🧑\u200d🚀, before x
			wantLine2: 3,
		},
		{
			name:      "regional indicator flag",
			text:      "abcd\n🇯🇵x\nabcd",
			startCol:  1,
			wantLine1: 0, // before 🇯🇵, not between 🇯 and 🇵
			wantLine2: 1,
		},
		{
			name:      "second regional indicator flag",
			text:      "abcd\n🇺🇸🇯🇵x\nabcd",
			startCol:  3,
			wantLine1: 2, // between 🇺🇸 and 🇯🇵, not inside 🇯🇵
			wantLine2: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ct := newEditorTest(t, "", tc.text)
			off := ct.st.Buffer.Offset(Pos{Line: 0, Col: tc.startCol})
			ct.st.Select(off, off)
			ct.tt.Frame()

			ct.run(AddCursorBelow)
			if got, want := caretPositions(ct), [][2]int{{0, tc.startCol}, {1, tc.wantLine1}}; !slices.Equal(got, want) {
				t.Fatalf("after first AddCursorBelow: %v, want %v", got, want)
			}
			ct.run(AddCursorBelow)
			if got, want := caretPositions(ct), [][2]int{{0, tc.startCol}, {1, tc.wantLine1}, {2, tc.wantLine2}}; !slices.Equal(got, want) {
				t.Fatalf("after second AddCursorBelow: %v, want %v", got, want)
			}

			// Going upward from line 2 snaps line 1 identically and keeps goalCol for line 0.
			off2 := ct.st.Buffer.Offset(Pos{Line: 2, Col: tc.startCol})
			ct.st.Select(off2, off2)
			ct.tt.Frame()
			ct.run(AddCursorAbove)
			ct.run(AddCursorAbove)
			if got, want := caretPositions(ct), [][2]int{{0, tc.wantLine2}, {1, tc.wantLine1}, {2, tc.startCol}}; !slices.Equal(got, want) {
				t.Fatalf("after two AddCursorAbove: %v, want %v", got, want)
			}
		})
	}
}

func TestAddCursorTakeBackSkipsRemovedCarets(t *testing.T) {
	optionClickCaret := func(t *testing.T, ct *editorTest, line, col int) {
		t.Helper()
		off := ct.st.Buffer.Offset(Pos{Line: line, Col: col})
		r, ok := ct.st.Rect(off)
		if !ok {
			t.Fatalf("Rect(%d) not visible", off)
		}
		ct.tt.ClickAtWith(ui.Alt, r.X, r.Y+r.H/2)
		ct.tt.Frame()
	}

	t.Run("removing newest added caret with Option-click", func(t *testing.T) {
		ct := newEditorTest(t, "", "abcd\nefgh\nijkl\nmnop")
		ct.st.Select(2, 2)
		ct.tt.Frame()

		ct.run(AddCursorBelow)
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{0, 2}, {1, 2}, {2, 2}}; !slices.Equal(got, want) {
			t.Fatalf("after two AddCursorBelow: %v, want %v", got, want)
		}

		// Option-click the newest caret (line 2) away.
		optionClickCaret(t, ct, 2, 2)
		if got, want := caretPositions(ct), [][2]int{{0, 2}, {1, 2}}; !slices.Equal(got, want) {
			t.Fatalf("after Option-click removal: %v, want %v", got, want)
		}

		// One AddCursorAbove must take back the newest remaining added caret (line 1).
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{0, 2}}; !slices.Equal(got, want) {
			t.Fatalf("after AddCursorAbove take-back: %v, want %v", got, want)
		}
	})

	t.Run("removing an older added caret leaves later take-back clean", func(t *testing.T) {
		ct := newEditorTest(t, "", "0000\nabcd\nefgh\nijkl")
		off := ct.st.Buffer.Offset(Pos{Line: 1, Col: 2})
		ct.st.Select(off, off)
		ct.tt.Frame()

		ct.run(AddCursorBelow)
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{1, 2}, {2, 2}, {3, 2}}; !slices.Equal(got, want) {
			t.Fatalf("after two AddCursorBelow: %v, want %v", got, want)
		}

		// Remove the middle caret (line 2), leaving lines 1 and 3.
		optionClickCaret(t, ct, 2, 2)
		if got, want := caretPositions(ct), [][2]int{{1, 2}, {3, 2}}; !slices.Equal(got, want) {
			t.Fatalf("after removing middle caret: %v, want %v", got, want)
		}

		// First AddCursorAbove takes back line 3.
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{1, 2}}; !slices.Equal(got, want) {
			t.Fatalf("after first AddCursorAbove: %v, want %v", got, want)
		}

		// Second AddCursorAbove skips the dead line-2 entry and adds line 0.
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{0, 2}, {1, 2}}; !slices.Equal(got, want) {
			t.Fatalf("after second AddCursorAbove: %v, want %v", got, want)
		}
	})

	t.Run("caret merged away by an edit is skipped on take-back", func(t *testing.T) {
		ct := newEditorTest(t, "", "000\naa\n\n\nccc")
		off := ct.st.Buffer.Offset(Pos{Line: 1, Col: 0})
		ct.st.Select(off, off)
		ct.tt.Frame()

		// Add below onto empty lines 2 and 3.
		ct.run(AddCursorBelow)
		ct.run(AddCursorBelow)
		if got, want := caretPositions(ct), [][2]int{{1, 0}, {2, 0}, {3, 0}}; !slices.Equal(got, want) {
			t.Fatalf("after two AddCursorBelow: %v, want %v", got, want)
		}

		// Delete merges the line-2 and line-3 carets (keeping the newer id on line 2),
		// dropping the older added id from sels while it stays on addStack.
		ct.run(Delete)
		if got, want := caretPositions(ct), [][2]int{{1, 0}, {2, 0}}; !slices.Equal(got, want) {
			t.Fatalf("after Delete merge: %v, want %v", got, want)
		}

		// First AddCursorAbove takes back the surviving added caret; second skips the dead id
		// and adds a caret on line 0 instead of doing nothing.
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{1, 0}}; !slices.Equal(got, want) {
			t.Fatalf("after first AddCursorAbove: %v, want %v", got, want)
		}
		ct.run(AddCursorAbove)
		if got, want := caretPositions(ct), [][2]int{{0, 0}, {1, 0}}; !slices.Equal(got, want) {
			t.Fatalf("after second AddCursorAbove: %v, want %v", got, want)
		}
	})
}
