package editor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestKillBufferAndYank(t *testing.T) {
	t.Run("Ctrl-k kills to kill buffer without overwriting system clipboard and Ctrl-y yanks", func(t *testing.T) {
		ct := newEditorTest(t, "", "hello| world\nsecond line\nthird")
		ct.tt.SetClipboard("keep me")

		if !ct.st.Run(CutToLineEnd) {
			t.Fatal("CutToLineEnd returned false")
		}
		ct.want("hello|\nsecond line\nthird")
		if got := ct.tt.Clipboard(); got != "keep me" {
			t.Fatalf("system clipboard = %q, want %q", got, "keep me")
		}
		if got := ct.st.KillBuffer(); got != " world" {
			t.Fatalf("KillBuffer = %q, want %q", got, " world")
		}

		// Consecutive CutToLineEnd appends the newline, then the next line.
		if !ct.st.Run(CutToLineEnd) {
			t.Fatal("second CutToLineEnd returned false")
		}
		ct.want("hello|second line\nthird")
		if got := ct.st.KillBuffer(); got != " world\n" {
			t.Fatalf("KillBuffer after second kill = %q, want %q", got, " world\n")
		}
		if !ct.st.Run(CutToLineEnd) {
			t.Fatal("third CutToLineEnd returned false")
		}
		ct.want("hello|\nthird")
		if got := ct.st.KillBuffer(); got != " world\nsecond line" {
			t.Fatalf("KillBuffer after third kill = %q, want %q", got, " world\nsecond line")
		}

		// Move away and yank: restores killed text and leaves system clipboard untouched.
		ct.st.Select(ct.st.Buffer.Len(), ct.st.Buffer.Len())
		if !ct.st.Run(Yank) {
			t.Fatal("Yank returned false")
		}
		ct.want("hello\nthird world\nsecond line|")
		if got := ct.tt.Clipboard(); got != "keep me" {
			t.Fatalf("system clipboard after Yank = %q, want %q", got, "keep me")
		}
		// Repeated Yank inserts the same kill buffer again.
		if !ct.st.Run(Yank) {
			t.Fatal("second Yank returned false")
		}
		ct.want("hello\nthird world\nsecond line world\nsecond line|")
	})

	t.Run("non-kill action breaks consecutive kill append", func(t *testing.T) {
		ct := newEditorTest(t, "", "|one\ntwo\nthree")
		ct.st.Run(CutToLineEnd)
		ct.want("|\ntwo\nthree")
		// Moving breaks the kill chain even if caret returns or stays.
		ct.st.Run(MoveRight)
		ct.st.Run(MoveLeft)
		ct.st.Run(CutToLineEnd)
		ct.want("|two\nthree")
		if got := ct.st.KillBuffer(); got != "\n" {
			t.Fatalf("KillBuffer after intervening move = %q, want %q", got, "\n")
		}

		// Typing breaks the kill chain too.
		ct.st.Run(CutToLineEnd)
		if got := ct.st.KillBuffer(); got != "\ntwo" {
			t.Fatalf("KillBuffer after consecutive kill = %q, want %q", got, "\ntwo")
		}
		ct.tt.Type("X")
		ct.st.Run(CutToLineEnd)
		if got := ct.st.KillBuffer(); got != "\n" {
			t.Fatalf("KillBuffer after typing = %q, want %q", got, "\n")
		}
	})

	t.Run("CutToLineEnd at EOF is a no-op and preserves kill buffer", func(t *testing.T) {
		ct := newEditorTest(t, "", "abc|def")
		ct.st.Run(CutToLineEnd)
		ct.want("abc|")
		if ct.st.Run(CutToLineEnd) {
			t.Fatal("CutToLineEnd at EOF should return false")
		}
		if got := ct.st.KillBuffer(); got != "def" {
			t.Fatalf("KillBuffer at EOF = %q, want %q", got, "def")
		}
	})

	t.Run("Yank undo behaviour mirrors Paste", func(t *testing.T) {
		ct := newEditorTest(t, "", "a|bc")
		// Empty kill buffer is a no-op with no undo step.
		if ct.st.Run(Yank) {
			t.Fatal("Yank with empty kill buffer should return false")
		}
		if ct.st.Buffer.CanUndo() {
			t.Fatal("empty Yank created an undo step")
		}

		ct.st.Run(CutToLineEnd)
		ct.want("a|")
		ct.tt.Type("X")
		ct.want("aX|")
		ct.st.Run(Yank)
		ct.want("aXbc|")
		// Yank is its own undo step, not merged with preceding typing.
		if got, want := ct.st.Buffer.UndoName(), ct.st.ed.texts.UndoStep("paste"); got != want {
			t.Fatalf("UndoName = %q, want %q", got, want)
		}
		ct.st.Run(Yank)
		ct.want("aXbcbc|")
		ct.st.Run(Undo)
		ct.want("aXbc|")
		ct.st.Run(Undo)
		ct.want("aX|")
		ct.st.Run(Undo)
		ct.want("a|")
	})

	t.Run("multi-caret kill and yank mirror Paste splitting", func(t *testing.T) {
		// Kill with 2 carets, consecutive append per caret, yank back at 2 carets.
		ct := newEditorTest(t, "", "|aaa\nbbb\n|ccc\nddd")
		ct.st.Run(CutToLineEnd)
		ct.want("|\nbbb\n|\nddd")
		ct.st.Run(CutToLineEnd)
		ct.want("|bbb\n|ddd")
		ct.st.Run(Yank)
		ct.want("aaa\n|bbb\nccc\n|ddd")

		// Single-caret multi-line kill splits one line per caret when yanking at matching caret count.
		ct = newEditorTest(t, "", "|first\nsecond\n---\n\n")
		ct.st.Run(CutToLineEnd)
		ct.st.Run(CutToLineEnd)
		ct.st.Run(CutToLineEnd)
		ct.want("|\n---\n\n")
		if got := ct.st.KillBuffer(); got != "first\nsecond" {
			t.Fatalf("KillBuffer = %q, want %q", got, "first\nsecond")
		}
		// Place two carets on the two empty lines at the bottom.
		end := ct.st.Buffer.Len()
		ct.st.SetSelections(Selection{end - 1, end - 1}, Selection{end, end})
		ct.st.Run(Yank)
		ct.want("\n---\nfirst|\nsecond|")

		// Single-line kill duplicates across multiple carets.
		ct = newEditorTest(t, "", "x|y\n|a\n|b")
		ct.st.Select(1, 1)
		ct.st.Run(CutToLineEnd)
		ct.st.SetSelections(Selection{2, 2}, Selection{4, 4})
		ct.st.Run(Yank)
		ct.want("x\ny|a\ny|b")
	})

	t.Run("read-only editor refuses CutToLineEnd and Yank", func(t *testing.T) {
		ct := newEditorTest(t, "", "|abc")
		ct.st.Run(CutToLineEnd)
		ct.st.Buffer.Set("xyz")
		ct.st.Select(0, 0)
		ct.st.ReadOnly = true
		ct.tt.Frame()
		if ct.st.Run(CutToLineEnd) {
			t.Fatal("CutToLineEnd succeeded on read-only editor")
		}
		if ct.st.Run(Yank) {
			t.Fatal("Yank succeeded on read-only editor")
		}
		if got := ct.st.Buffer.String(); got != "xyz" {
			t.Fatalf("buffer = %q, want xyz", got)
		}
	})

	t.Run("Mac keymap binds Ctrl-y to Yank and PC keymap keeps Ctrl-y as Redo", func(t *testing.T) {
		has := func(bs []Binding, mods ui.Modifiers, key ui.Key, cmd Command) bool {
			return slices.Contains(bs, Binding{Mods: mods, Key: key, Command: cmd})
		}
		if !has(macCodeBindings(), ui.Ctrl, ui.KeyK, CutToLineEnd) {
			t.Fatal("Mac bindings missing Ctrl-k -> CutToLineEnd")
		}
		if !has(macCodeBindings(), ui.Ctrl, ui.KeyY, Yank) {
			t.Fatal("Mac bindings missing Ctrl-y -> Yank")
		}
		if !has(pcCodeBindings(), ui.Ctrl, ui.KeyY, Redo) {
			t.Fatal("PC bindings lost Ctrl-y -> Redo")
		}
		if has(pcCodeBindings(), ui.Ctrl, ui.KeyY, Yank) {
			t.Fatal("PC bindings should not bind Ctrl-y to Yank")
		}
		if got, ok := CommandNamed("yank"); !ok || got != Yank || Yank.String() != "yank" {
			t.Fatalf("CommandNamed(yank) = (%v, %v), Yank.String() = %q", got, ok, Yank.String())
		}
	})
}
