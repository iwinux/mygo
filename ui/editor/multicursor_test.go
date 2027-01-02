package editor

import (
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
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

func TestGraphemeLeftHandlesZWJ(t *testing.T) {
	r := rope.New("🧑\u200d🚀x")
	afterZWJ := len("🧑\u200d")
	if got, want := graphemeRight(r, 0), len("🧑\u200d🚀"); got != want {
		t.Fatalf("graphemeRight(0) = %d, want %d", got, want)
	}
	if got := graphemeLeft(r, afterZWJ); got != 0 {
		t.Fatalf("graphemeLeft(%d) = %d, want 0 (start of the ZWJ cluster)", afterZWJ, got)
	}
	if got := graphemeLeft(r, graphemeRight(r, 0)); got != 0 {
		t.Fatalf("graphemeLeft(cluster end) = %d, want 0", got)
	}

	// A joiner after a line break must not step back across it.
	line := "x\n\u200d🧑"
	rl := rope.New(line)
	if got := graphemeLeft(rl, len(line)); got < len("x\n") {
		t.Fatalf("graphemeLeft(%d) = %d, crossed the line break at %d", len(line), got, len("x\n"))
	}
}
