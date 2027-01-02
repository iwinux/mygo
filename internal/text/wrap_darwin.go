package text

// Core Text's wrapping from one line (wrap.go). Core Text finds line breaks
// a line at a time, opening a line for each and shaping it into glyphs
// through a call for each of its properties. But a line of Latin text is a run
// of the glyphs of the whole text, moved back to the start of the line. So a
// text kept across widths (keptTypesetter) is shaped once into one line, whose
// glyphs its lines take, as GPUI does.
//
// Lines break where Core Text surely would: at the spaces before plain words.
// What could tell them apart goes to Core Text, line by line, or whole: all but
// plain Latin text, and a line ending where the next word does not fit and may
// break inside itself, or is too long for a line. And the first texts of a font,
// and one in every few hundred after them, are also wrapped by Core Text: a font
// where the two differ is left to it from then on.

// shapeWhole shapes a kept text into one line, or returns nil if it does not
// come out as one run with a glyph for each rune.
func (e *coreText) shapeWhole(typesetter uintptr, text []rune, italic bool) *shapedWhole {
	n := len(text)
	line := ct.typesetterCreateLine(typesetter, cfRange{0, n})
	if line == 0 {
		return nil
	}
	defer ct.release(line)
	runs := ct.lineGetGlyphRuns(line)
	if ct.arrayGetCount(runs) != 1 {
		return nil
	}
	run := ct.arrayGetValueAtIndex(runs, 0)
	if ct.runGetGlyphCount(run) != n || ct.runGetStatus(run)&ctRunStatusRightToLeft != 0 {
		return nil
	}
	attrs := ct.runGetAttributes(run)
	w := &shapedWhole{
		font:     e.runFont(ct.dictionaryGetValue(attrs, ct.fontAttributeName), italic != (ct.dictionaryGetValue(attrs, e.italic) != 0)),
		ids:      make([]uint32, n),
		advances: make([]float32, n),
		pens:     make([]float64, n+1),
	}
	e.runIDs = growTo(e.runIDs, n)
	e.runPoints = growTo(e.runPoints, n)
	e.runAdvances = growTo(e.runAdvances, n)
	e.runIndices = growTo(e.runIndices, n)
	all := cfRange{}
	ct.runGetGlyphs(run, all, &e.runIDs[0])
	ct.runGetPositions(run, all, &e.runPoints[0])
	ct.runGetAdvances(run, all, &e.runAdvances[0])
	ct.runGetStringIndices(run, all, &e.runIndices[0])
	for i := range n {
		if e.runIndices[i] != i || e.runPoints[i].y != 0 {
			return nil
		}
		w.ids[i] = uint32(e.runIDs[i])
		w.advances[i] = float32(e.runAdvances[i].w)
		w.pens[i] = e.runPoints[i].x
	}
	w.pens[n] = w.pens[n-1] + e.runAdvances[n-1].w
	return w
}

// wrapKept wraps a kept text from its one line, or returns nil for Core Text to
// wrap it.
func (e *coreText) wrapKept(kept *keptTypesetter, text []rune, style Style, width float32) []shapedLine {
	f := e.wrapFonts[kept.font]
	if f == nil {
		f = &wrapFont{}
		e.wrapFonts[kept.font] = f
	}
	if f.disagreed {
		return nil
	}
	if !kept.shaped {
		kept.shaped = true
		kept.whole = e.shapeWhole(kept.typesetter, text, style.Italic)
	}
	w := kept.whole
	if w == nil {
		return nil
	}
	if !f.spaceKnown {
		f.spaceKnown = true
		f.space = -1
		if run := oneRun(e.shapeText([]rune{' '}, Style{Size: style.Size, Family: style.Family, Weight: style.Weight, Italic: style.Italic}, nil, 0, false, false)); run != nil && len(run.glyphs) == 1 {
			f.space = run.glyphs[0].Advance
		}
	}
	if f.space < 0 {
		return nil
	}
	n := len(text)
	limit := float64(width) + 1.0/1024
	var lines []shapedLine
	mark := len(e.shapeScratch.lines)
	indexed := false
	var win wrapWindow
	if n > windowThreshold {
		win.e, win.kept, win.text, win.style = e, kept, text, style
		defer win.release()
	}
	prev := 0
	for start := 0; start < n; {
		end, pen, plain := start, w.pens[start], true
		for i := start; i < n; {
			// A word and the spaces after it, which take no room.
			word := i
			for i < n && text[i] != ' ' {
				i++
				if w.pens[i]-pen > limit {
					// Past the line's width: do not scan a long word to its end.
					break
				}
			}
			fits := w.pens[i]-pen <= limit
			if !fits {
				// Only the word after words that fit is checked whole: the
				// first word does not need it, and a long word is not scanned
				// again at each line of itself.
				if end > start {
					for i < n && text[i] != ' ' {
						i++
					}
					plain = plainWord(text[word:i])
				}
				break
			}
			plain = plainWord(text[word:i])
			for i < n && text[i] == ' ' {
				i++
			}
			end = i
		}
		if end == start || end < n && !plain {
			// The first word does not fit, or the next may break inside.
			var count int
			if n > windowThreshold {
				count = win.suggest(start, prev, limit)
			} else {
				// A short text's kept typesetter breaks its lines cheaply; a
				// window would build and release one for each layout.
				count = max(ct.suggestLineBreak(kept.typesetter, start, limit), 1)
			}
			line := ct.typesetterCreateLine(kept.typesetter, cfRange{start, count})
			if line == 0 {
				return nil
			}
			if !indexed {
				e.index = runeIndex(e.index, n)
				indexed = true
			}
			lines = e.addLine(mark, e.line(line, e.index, n, style.Italic))
			ct.release(line)
			prev, start = start, start+count
			continue
		}
		glyphs := e.glyphRoom(end - start)
		for i := start; i < end; i++ {
			glyphs[i-start] = Glyph{Font: w.font, ID: w.ids[i], X: float32(w.pens[i] - pen), Advance: w.advances[i], Cluster: i}
		}
		if end < n {
			glyphs[end-start-1].Advance = f.space
		}
		line := shapedLine{start: start, end: end, runs: e.addRun(len(e.shapeScratch.runs), shapedRun{font: w.font, start: start, end: end, glyphs: glyphs})}
		lines = e.addLine(mark, line)
		prev, start = start, end
	}
	f.lines++
	if f.checked < wrapCheckedFirst || f.lines%wrapCheckedEvery == 0 {
		if !indexed {
			e.index = runeIndex(e.index, n)
			indexed = true
		}
		var shaped []shapedLine
		// Check a long text over bounded typesetters too: one typesetter
		// breaks its lines in time growing with where each starts, so
		// checking a long line on it would scan it from its start at each line.
		if n > windowThreshold {
			u16 := make([]uint16, n)
			for i, r := range text {
				u16[i] = uint16(r)
			}
			shaped, _ = e.typesetWindowed(kept.font, u16, e.index, text, style, nil, width, false, "")
		}
		if shaped == nil {
			shaped = e.typesetLines(kept.typesetter, 0, n, width, nil, false, false, e.index, style.Italic)
		}
		if !sameLines(lines, shaped) {
			f.disagreed = true
			return shaped
		}
		f.checked++
	}
	return lines
}

// wrapWindow suggests Core Text's line breaks within a bounded window of a kept
// plain Latin text. A line break on one typesetter costs more the further into
// its typesetter it starts, so suggesting each line on the kept typesetter of a
// long line rescans it from its start at each line. A window is short enough to
// lay out as a short text, and starts at the line before so shaping sees the
// context of the line before, as typesetWindowed does.
type wrapWindow struct {
	e        *coreText
	kept     *keptTypesetter
	text     []rune
	style    Style
	ts       uintptr
	from, to int
	u16      []uint16
}

func (w *wrapWindow) release() {
	if w.ts != 0 {
		ct.release(w.ts)
		w.ts = 0
	}
}

func (w *wrapWindow) suggest(start, prev int, limit float64) int {
	n := len(w.text)
	if w.ts != 0 && start >= w.from && start < w.to {
		count := max(ct.suggestLineBreak(w.ts, start-w.from, limit), 1)
		if start+count < w.to || w.to == n {
			return count
		}
	}
	w.release()
	from := min(prev, start)
	size := windowSize
	for {
		to := min(n, start+size)
		if to-from > typesetterLimit {
			// A line wider than a short typesetter lays out: ask the kept one.
			return max(ct.suggestLineBreak(w.kept.typesetter, start, limit), 1)
		}
		w.u16 = growTo(w.u16, to-from)
		for i, r := range w.text[from:to] {
			w.u16[i] = uint16(r)
		}
		ts := w.e.newTypesetter(w.kept.font, w.u16[:to-from], w.text[from:to], w.style, nil, false, "")
		if ts == 0 {
			return max(ct.suggestLineBreak(w.kept.typesetter, start, limit), 1)
		}
		count := max(ct.suggestLineBreak(ts, start-from, limit), 1)
		if start+count < to || to == n {
			w.ts, w.from, w.to = ts, from, to
			return count
		}
		ct.release(ts)
		size *= 2
		if size > n {
			size = n
		}
	}
}

// measureWrappedLines counts the lines text wraps into at width using the
// kept whole-line shaping, allocating nothing. Returns ok=false whenever Core
// Text must wrap or validate the font.
func (e *coreText) measureWrappedLines(text []rune, style Style, width float32, rtl, wholeWords bool) (int, *Font, bool) {
	if len(text) == 0 || width <= 0 {
		return 0, nil, false
	}
	lang := style.Lang
	if ct.languageName == 0 || !languageShapes(text, lang) {
		lang = ""
	}
	if !wrapsWhole(style, rtl, wholeWords, lang) {
		return 0, nil, false
	}
	font := e.ctFont(style)
	if font == 0 {
		return 0, nil, false
	}
	key := typesetterKey{font, rtl, lang, style.LetterSpacing, noKerning(style.Features), textHash(e.textSeed, text)}
	kept, ok := e.typesetters[key]
	if !ok || !kept.latin || kept.whole == nil || len(kept.text) != len(text) {
		return 0, nil, false
	}
	for i, r := range text {
		if kept.text[i] != r {
			return 0, nil, false
		}
	}
	f := e.wrapFonts[kept.font]
	if f == nil || f.disagreed || f.checked < wrapCheckedFirst || !f.spaceKnown || f.space < 0 {
		return 0, nil, false
	}
	kept.used = e.frame
	w := kept.whole
	n := len(text)
	limit := float64(width) + 1.0/1024
	lines := 0
	for start := 0; start < n; {
		end, pen, plain := start, w.pens[start], true
		for i := start; i < n; {
			word := i
			for i < n && text[i] != ' ' {
				i++
			}
			fits := w.pens[i]-pen <= limit
			plain = plainWord(text[word:i])
			if !fits {
				break
			}
			for i < n && text[i] == ' ' {
				i++
			}
			end = i
		}
		if end == start || end < n && !plain {
			return 0, nil, false
		}
		lines++
		start = end
	}
	return lines, w.font, true
}
