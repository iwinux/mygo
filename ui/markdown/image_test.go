package markdown

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func hasImageEntry(o *Options, url string) bool {
	o.images.mu.Lock()
	defer o.images.mu.Unlock()
	_, ok := o.images.entries[url]
	return ok
}

func imageCacheStats(o *Options) (entries, running int, held int64) {
	o.images.mu.Lock()
	defer o.images.mu.Unlock()
	return len(o.images.entries), o.images.running, o.images.held
}

func imageLoaded(tt *ui.Tester, name string, wantW, wantH float32) bool {
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleImage, name)
	return ok && a.Bounds.W == wantW && a.Bounds.H == wantH
}

func TestLoadImageConcurrencyLimit(t *testing.T) {
	const total = 20
	var b strings.Builder
	for i := range total {
		fmt.Fprintf(&b, "![img %d](img-%d.png)\n\n", i, i)
	}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	started := make(chan string, total)
	gate := make(chan struct{})
	var current, peak, loaded atomic.Int32
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		n := current.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		started <- url
		select {
		case <-gate:
		case <-loadCtx.Done():
			current.Add(-1)
			return nil, loadCtx.Err()
		case <-ctx.Done():
			current.Add(-1)
			return nil, ctx.Err()
		}
		current.Add(-1)
		loaded.Add(1)
		return bmp, nil
	}}
	tt := ui.NewTester(func() { View(b.String(), o) }, 400, 800)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "a worker to start", started)
	}
	if _, running, _ := imageCacheStats(o); running != imageLoadWorkers {
		t.Fatalf("running = %d, want %d", running, imageLoadWorkers)
	}
	if got := peak.Load(); got > imageLoadWorkers {
		t.Fatalf("peak concurrent loads = %d, want <= %d", got, imageLoadWorkers)
	}

	close(gate)
	wait.Until(t, "all images to load", func() bool {
		tt.Frame()
		return loaded.Load() == total
	})
	if got := peak.Load(); got > imageLoadWorkers {
		t.Fatalf("peak concurrent loads = %d, want <= %d", got, imageLoadWorkers)
	}
}

func TestLoadImageCancelOnUnmount(t *testing.T) {
	const total = 12
	var b strings.Builder
	for i := range total {
		fmt.Fprintf(&b, "![img %d](cancel-%d.png)\n\n", i, i)
	}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	started := make(chan string, total)
	canceled := make(chan string, total)
	var phase atomic.Int32
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		if phase.Load() == 1 {
			return bmp, nil
		}
		started <- url
		select {
		case <-loadCtx.Done():
			canceled <- url
			return nil, loadCtx.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(shown.Get, func() { View(b.String(), o) })
	}, 400, 600)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "in-flight load to start", started)
	}

	// Unmounting cancels in-flight loads and drops queued ones before they start.
	shown.Set(false)
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "in-flight load to be canceled", canceled)
	}
	wait.Until(t, "workers to drain", func() bool {
		entries, running, held := imageCacheStats(o)
		return entries == 0 && running == 0 && held == 0
	})
	if extra := len(started); extra != 0 {
		t.Fatalf("%d queued loads started after unmount", extra)
	}

	// Mounting again loads fresh now that canceled entries were not cached.
	phase.Store(1)
	shown.Set(true)
	tt.Frame()
	wait.Until(t, "remounted images to load", func() bool {
		return imageLoaded(tt, "img 0", 12, 12)
	})
}

func TestLoadImageCancelOnDocumentChange(t *testing.T) {
	var oldDoc strings.Builder
	for i := range 10 {
		fmt.Fprintf(&oldDoc, "![old %d](old-%d.png)\n\n", i, i)
	}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 16)))
	startedOld := make(chan string, 10)
	canceledOld := make(chan string, 10)
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		if url == "new.png" {
			return bmp, nil
		}
		startedOld <- url
		select {
		case <-loadCtx.Done():
			canceledOld <- url
			return nil, loadCtx.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	doc := ui.NewSignal(oldDoc.String())
	tt := ui.NewTester(func() { View(doc.Get, o) }, 400, 600)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "old doc load to start", startedOld)
	}

	doc.Set("![fresh](new.png)\n")
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "old doc load to cancel", canceledOld)
	}
	wait.Until(t, "new doc image to show", func() bool {
		return imageLoaded(tt, "fresh", 16, 16)
	})
	if extra := len(startedOld); extra != 0 {
		t.Fatalf("%d queued old-doc loads started after document switch", extra)
	}
}

func TestLoadImageSharedViewCancelsOnLastUnmount(t *testing.T) {
	started := make(chan struct{}, 2)
	canceled := make(chan struct{}, 2)
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		started <- struct{}{}
		select {
		case <-loadCtx.Done():
			canceled <- struct{}{}
			return nil, loadCtx.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	showA := ui.NewSignal(true)
	showB := ui.NewSignal(true)
	first := ui.NewTester(func() {
		ui.Show(showA.Get, func() { View(imageTestSource, o) })
	}, 200, 120)
	defer first.Close()
	second := ui.NewTester(func() {
		ui.Show(showB.Get, func() { View(imageTestSource, o) })
	}, 200, 120)
	defer second.Close()
	first.Frame()
	second.Frame()

	wait.For(t, "shared load to start", started)

	// Unmounting only the first view keeps the shared load alive.
	showA.Set(false)
	first.Frame()
	select {
	case <-canceled:
		t.Fatal("shared load was canceled while another view was still mounted")
	default:
	}

	// Unmounting the last view cancels it.
	showB.Set(false)
	second.Frame()
	wait.For(t, "shared load to cancel after last unmount", canceled)
}

func TestSetImageCancelsInFlightAndQueuedLoads(t *testing.T) {
	const total = imageLoadWorkers + 2
	var b strings.Builder
	for i := range total {
		fmt.Fprintf(&b, "![img %d](img-%d.png)\n\n", i, i)
	}
	red := color.RGBA{R: 240, G: 15, B: 30, A: 255}
	green := color.RGBA{R: 20, G: 200, B: 40, A: 255}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))

	var mu sync.Mutex
	seen := map[string]bool{}
	started := make(chan string, total)
	canceled0 := make(chan struct{}, 1)
	release := make(chan struct{})
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		mu.Lock()
		seen[url] = true
		mu.Unlock()
		started <- url
		select {
		case <-loadCtx.Done():
			if url == "img-0.png" {
				canceled0 <- struct{}{}
			}
			return nil, loadCtx.Err()
		case <-release:
			return bmp, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	tt := ui.NewTester(func() { View(b.String(), o) }, 400, 600)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "initial worker to start", started)
	}

	// SetImage cancels an in-flight load and skips a queued one.
	o.SetImage("img-0.png", markdownTestBitmap(red))
	queuedURL := fmt.Sprintf("img-%d.png", total-1)
	o.SetImage(queuedURL, markdownTestBitmap(green))

	wait.For(t, "img-0.png load to cancel", canceled0)
	close(release)
	wait.Until(t, "all remaining loads to finish", func() bool {
		_, running, _ := imageCacheStats(o)
		return running == 0
	})

	mu.Lock()
	calledQueued := seen[queuedURL]
	mu.Unlock()
	if calledQueued {
		t.Fatalf("LoadImage was called for %q after SetImage populated it while queued", queuedURL)
	}
}

func TestLoadImageCacheEvictionLRU(t *testing.T) {
	// Each 10×10 RGBA bitmap is 400 bytes; limit 800 bytes holds at most 2.
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	var mu sync.Mutex
	loads := map[string]int{}
	o := &Options{
		LoadImage: func(_ context.Context, url string) (ui.ImageSource, error) {
			mu.Lock()
			loads[url]++
			mu.Unlock()
			return bmp, nil
		},
	}
	o.images.limit = 800

	// SetImage entries are never evicted by LRU.
	o.SetImage("pinned.png", bmp)

	loadAndUnmount := func(url string) {
		shown := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.Show(shown.Get, func() { View("![pic]("+url+")\n", o) })
		}, 200, 120)
		defer tt.Close()
		wait.Until(t, url+" to show", func() bool {
			return imageLoaded(tt, "pic", 10, 10)
		})
		shown.Set(false)
		tt.Frame()
	}

	loadAndUnmount("a.png")
	loadAndUnmount("b.png")
	// Touch a.png so b.png becomes least-recently used; a.png is still cached.
	loadAndUnmount("a.png")

	mu.Lock()
	if loads["a.png"] != 1 || loads["b.png"] != 1 {
		t.Fatalf("loads after touching a.png = %v, want a=1 b=1", loads)
	}
	mu.Unlock()

	// Loading c.png pushes held to 1200 > 800 and evicts b.png, keeping a.png and c.png.
	loadAndUnmount("c.png")
	if hasImageEntry(o, "b.png") {
		t.Fatal("b.png was not evicted despite exceeding cache limit")
	}
	if !hasImageEntry(o, "a.png") || !hasImageEntry(o, "c.png") || !hasImageEntry(o, "pinned.png") {
		t.Fatal("recently used or SetImage entries were unexpectedly evicted")
	}
	if _, _, held := imageCacheStats(o); held > 800 {
		t.Fatalf("held = %d, want <= 800", held)
	}

	// Reloading b.png invokes LoadImage again.
	loadAndUnmount("b.png")
	mu.Lock()
	bLoads := loads["b.png"]
	mu.Unlock()
	if bLoads != 2 {
		t.Fatalf("b.png load count = %d, want 2 after eviction", bLoads)
	}

	// Mounted images are not evicted while still shown, then evicted on unmount.
	showAll := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(showAll.Get, func() {
			View("![m1](m1.png)\n\n![m2](m2.png)\n\n![m3](m3.png)\n", o)
		})
	}, 200, 300)
	defer tt.Close()
	wait.Until(t, "three mounted images to load", func() bool {
		tt.Frame()
		a1, ok1 := tt.AccessByRole(ui.RoleImage, "m1")
		a2, ok2 := tt.AccessByRole(ui.RoleImage, "m2")
		a3, ok3 := tt.AccessByRole(ui.RoleImage, "m3")
		return ok1 && ok2 && ok3 && a1.Bounds.W == 10 && a2.Bounds.W == 10 && a3.Bounds.W == 10
	})
	if !hasImageEntry(o, "m1.png") || !hasImageEntry(o, "m2.png") || !hasImageEntry(o, "m3.png") {
		t.Fatal("mounted images were evicted while visible")
	}
	showAll.Set(false)
	tt.Frame()
	if _, _, held := imageCacheStats(o); held > 800 {
		t.Fatalf("held after unmounting = %d, want <= 800", held)
	}
}

func TestLoadImageFailedEntryDroppedOnUnmount(t *testing.T) {
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	var calls atomic.Int32
	doneFirst := make(chan struct{})
	o := &Options{LoadImage: func(_ context.Context, url string) (ui.ImageSource, error) {
		if calls.Add(1) == 1 {
			defer close(doneFirst)
			return nil, errors.New("temporary error")
		}
		return bmp, nil
	}}
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(shown.Get, func() { View("![flaky](flaky.png)\n", o) })
	}, 200, 120)
	defer tt.Close()
	tt.Frame()
	wait.For(t, "first load to fail", doneFirst)
	wait.Until(t, "failed load to finish", func() bool {
		_, running, _ := imageCacheStats(o)
		return running == 0
	})

	shown.Set(false)
	tt.Frame()
	if hasImageEntry(o, "flaky.png") {
		t.Fatal("failed load entry stayed in cache after unmount")
	}

	shown.Set(true)
	tt.Frame()
	wait.Until(t, "retry after unmount to succeed", func() bool {
		return imageLoaded(tt, "flaky", 12, 12)
	})
	if calls.Load() != 2 {
		t.Fatalf("LoadImage calls = %d, want 2", calls.Load())
	}
}

func TestClearImages(t *testing.T) {
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	startedSlow := make(chan struct{}, 1)
	canceledSlow := make(chan struct{}, 1)
	var aLoads atomic.Int32
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		if url == "slow.png" {
			startedSlow <- struct{}{}
			select {
			case <-loadCtx.Done():
				canceledSlow <- struct{}{}
				return nil, loadCtx.Err()
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		aLoads.Add(1)
		return bmp, nil
	}}
	o.SetImage("set.png", bmp)

	tt := ui.NewTester(func() { View("![a](a.png)\n\n![slow](slow.png)\n", o) }, 200, 200)
	defer tt.Close()
	wait.Until(t, "a.png to load", func() bool {
		return imageLoaded(tt, "a", 12, 12)
	})
	wait.For(t, "slow.png to start", startedSlow)

	o.ClearImages()
	wait.For(t, "slow.png to cancel on ClearImages", canceledSlow)
	wait.Until(t, "cache to drain after ClearImages", func() bool {
		entries, running, held := imageCacheStats(o)
		return entries == 0 && running == 0 && held == 0
	})

	again := ui.NewTester(func() { View("![a](a.png)\n", o) }, 200, 120)
	defer again.Close()
	wait.Until(t, "a.png to reload after ClearImages", func() bool {
		return aLoads.Load() == 2 && imageLoaded(again, "a", 12, 12)
	})
}

func TestFileImagesCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	load := FileImages(t.TempDir())
	src, err := load(ctx, "pic.png")
	if !errors.Is(err, context.Canceled) || src != nil {
		t.Fatalf("FileImages with canceled ctx = (%v, %v), want (nil, context.Canceled)", src, err)
	}
}

// blockImage returns an image source with a picture for the tests of
// images standing alone on their own lines.
func blockImage() *ui.Bitmap {
	return ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 20, 10)))
}

// A paragraph's image on a line of its own shows as a picture, splitting
// the paragraph's text above and below it, as GitHub draws it.
func TestImagesOnTheirOwnLines(t *testing.T) {
	bmp := blockImage()
	o := &Options{}
	o.SetImage("attachment:1", bmp)
	for _, c := range []struct {
		name, src, above, below string
	}{
		{"after text", "para line\n![x](attachment:1)\n", "para line", ""},
		{"before text", "![x](attachment:1)\nline after\n", "", "line after"},
		{"between text", "before\n![x](attachment:1)\nafter\n", "before", "after"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt := ui.NewTester(func() { View(c.src, o) }, 400, 300)
			tt.Frame()
			img, ok := accessNamed(tt, ui.RoleImage, "x")
			if !ok {
				t.Fatalf("no picture x in %q", tt.Texts())
			}
			if got := strings.Join(tt.Texts(), "\n"); strings.Contains(got, "[x]") {
				t.Errorf("shows the alt text in %q, want a picture", got)
			}
			if c.above != "" {
				r, ok := tt.Find(c.above)
				if !ok {
					t.Fatalf("no %q above the picture in %q", c.above, tt.Texts())
				}
				if img.Bounds.Y < float64(r.Y+r.H) {
					t.Errorf("%q at %+v is not above the picture at %+v", c.above, r, img.Bounds)
				}
			}
			if c.below != "" {
				r, ok := tt.Find(c.below)
				if !ok {
					t.Fatalf("no %q below the picture in %q", c.below, tt.Texts())
				}
				if img.Bounds.Y+img.Bounds.H > float64(r.Y) {
					t.Errorf("%q at %+v is not below the picture at %+v", c.below, r, img.Bounds)
				}
			}
		})
	}
}

// An image within a line of text keeps its description.
func TestImageWithinTextStaysAlt(t *testing.T) {
	o := &Options{}
	o.SetImage("a", blockImage())
	tt := ui.NewTester(func() { View("text ![x](a) text\n", o) }, 400, 200)
	tt.Frame()
	if !tt.HasText("text [x] text") {
		t.Errorf("texts %q, want the description within the line", tt.Texts())
	}
	if _, ok := accessNamed(tt, ui.RoleImage, "x"); ok {
		t.Error("an image within text drew a picture")
	}
}

// Two images on lines of their own show as two pictures, with the text
// around them.
func TestTwoImagesOnTheirOwnLines(t *testing.T) {
	o := &Options{}
	o.SetImage("a", blockImage())
	o.SetImage("b", blockImage())
	tt := ui.NewTester(func() { View("before\n![a](a)\n![b](b)\nafter\n", o) }, 400, 400)
	tt.Frame()
	a, ok := accessNamed(tt, ui.RoleImage, "a")
	if !ok {
		t.Fatalf("no picture a in %q", tt.Texts())
	}
	b, ok := accessNamed(tt, ui.RoleImage, "b")
	if !ok {
		t.Fatalf("no picture b in %q", tt.Texts())
	}
	if a.Bounds.Y >= b.Bounds.Y {
		t.Errorf("picture a at %+v is not above picture b at %+v", a.Bounds, b.Bounds)
	}
	if !tt.HasText("before") || !tt.HasText("after") {
		t.Errorf("texts %q, want the text before and after", tt.Texts())
	}
}

// The soft breaks of a paragraph keep their lines around an image on a
// line of its own, with and without Options.PreserveLineBreaks.
func TestImagesOnTheirOwnLinesPreserveLineBreaks(t *testing.T) {
	o := &Options{}
	o.SetImage("a", blockImage())
	const src = "one\ntwo\n![x](a)\nthree\nfour\n"
	for _, c := range []struct {
		preserve bool
		first    string
		second   string
	}{
		{false, "one two", "three four"},
		{true, "one\ntwo", "three\nfour"},
	} {
		o.PreserveLineBreaks = c.preserve
		tt := ui.NewTester(func() { View(src, o) }, 400, 300)
		tt.Frame()
		if _, ok := accessNamed(tt, ui.RoleImage, "x"); !ok {
			t.Errorf("preserve %v: no picture in %q", c.preserve, tt.Texts())
		}
		if !tt.HasText(c.first) || !tt.HasText(c.second) {
			t.Errorf("preserve %v: texts %q, want %q and %q", c.preserve, tt.Texts(), c.first, c.second)
		}
	}
}

// A task item's image on its continuation line shows as a picture, keeps
// its check box and text, and reports the item's source line.
func TestTaskItemImageOnContinuationLine(t *testing.T) {
	o := &Options{}
	o.SetImage("attachment:1", blockImage())
	var got []taskCall
	o.OnTask = func(line int, checked bool) { got = append(got, taskCall{line, checked}) }
	const src = "Intro.\n\n- [ ] item\n  ![x](attachment:1)\n"
	tt := ui.NewTester(func() { View(src, o) }, 400, 300)
	tt.Frame()
	img, ok := accessNamed(tt, ui.RoleImage, "x")
	if !ok {
		t.Fatalf("no picture x in %q", tt.Texts())
	}
	r, ok := tt.Find("item")
	if !ok {
		t.Fatalf("no item text in %q", tt.Texts())
	}
	if img.Bounds.Y < float64(r.Y+r.H) {
		t.Errorf("the picture at %+v is not below the item at %+v", img.Bounds, r)
	}
	boxes := checkBoxes(tt)
	if len(boxes) != 1 || boxes[0].States&platform.AccessChecked != 0 {
		t.Fatalf("check boxes %+v, want one unchecked", boxes)
	}
	clickBox(tt, boxes[0])
	if want := []taskCall{{3, true}}; !slices.Equal(got, want) {
		t.Errorf("OnTask got %v, want %v", got, want)
	}
}

// Copying a paragraph split around an image still copies its source as
// Markdown.
func TestImageLineParagraphCopyMarkdown(t *testing.T) {
	o := &Options{}
	o.SetImage("attachment:1", blockImage())
	const src = "para line\n![x](attachment:1)\nline after\n"
	tt := ui.NewTester(func() { View(src, o) }, 400, 300)
	tt.Frame()
	r, ok := tt.Find("para line")
	if !ok {
		t.Fatalf("no paragraph text in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	if got := tt.Clipboard(); got != "para line\nline after" {
		t.Errorf("copied text %q, want the paragraph's text", got)
	}
	md, err := tt.ClipboardData().Read(transfer.Markdown)
	if err != nil || string(md) != strings.TrimSuffix(src, "\n") {
		t.Errorf("copied Markdown %q (%v), want %q", md, err, strings.TrimSuffix(src, "\n"))
	}
}

// A finished view keeps the text parts of a split paragraph fixed, and,
// edited in place, draws what a view of the edited text draws: words and
// a link's tip changed in a part, a part gained or lost, and the
// paragraph split or no longer.
func TestSplitParagraphFollowsEditsInAFinishedView(t *testing.T) {
	o := &Options{}
	o.SetImage("attachment:1", blockImage())
	o.SetImage("attachment:2", blockImage())
	// The heading keeps the first character, so edits keep rows (st.gen).
	start := "# Note\n\nabove the [link](https://example.com \"One\")\n![x](attachment:1)\nbelow\n"
	src := ui.NewSignal(start)
	var v *ViewElement
	edited := ui.NewTester(func() { v = View(src, o) }, 400, 300)
	edited.Frame()
	split := 0
	walkRows(v.st.root, func(r *blockRow) {
		if !r.key.split {
			return
		}
		split++
		for _, part := range r.parts.Peek() {
			if part.images {
				continue
			}
			for _, pc := range part.pieces.Peek() {
				if pc.spans != nil || pc.tip != nil || pc.size != nil {
					t.Error("a piece of a split paragraph of a finished view has signals")
				}
			}
		}
	})
	if split != 1 {
		t.Fatalf("%d split paragraphs, want 1", split)
	}
	for _, e := range [][2]string{
		{"above the", "high above the"},
		{"\"One\"", "\"Two\""},
		{"below\n", "below\n![y](attachment:2)\n"},
		{"![x](attachment:1)\n", "![x](attachment:1) ![y](attachment:2)\n"},
		{"\nbelow\n", "\n"},
		{"high above the [link](https://example.com \"Two\")\n", ""},
		{"![x](attachment:1) ![y](attachment:2)\n", "plain ![x](attachment:1)\n"},
		{"plain ![x](attachment:1)\n", "plain\n![x](attachment:1)\nagain\n"},
	} {
		next := strings.Replace(src.Peek(), e[0], e[1], 1)
		if next == src.Peek() {
			t.Fatalf("%q is not in %q", e[0], next)
		}
		src.Set(next)
		edited.Frame()
		edited.Frame()
		fresh := ui.NewTester(func() { View(next, o) }, 400, 300)
		fresh.Frame()
		fresh.Frame()
		if !slices.Equal(edited.Image().Pix, fresh.Image().Pix) {
			t.Errorf("after %q → %q, the edited view draws otherwise than a view of %q", e[0], e[1], next)
		}
	}
}

// Options.Image receives each loaded block image's metadata and source
// offsets, can size it (both capping height and setting an explicit
// width, narrowed to the view while keeping its aspect ratio), and can
// attach a context menu; Options.ImageAlt rewrites the description on
// loaded images, loading placeholders, and inline images while keeping
// Markdown copy intact.
func TestImageHookSizesDecoratesAndTransformsAlt(t *testing.T) {
	tall := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 800, 1600)))
	wide := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1600, 800)))
	var seen []struct {
		dest, alt, title string
		start, end       int
	}
	var picked string
	cleanAlt := func(_, alt string) string {
		if before, _, ok := strings.Cut(alt, "|"); ok {
			return before
		}
		return alt
	}
	o := &Options{
		ImageAlt: cleanAlt,
		Image: func(v *ImageView) {
			seen = append(seen, struct {
				dest, alt, title string
				start, end       int
			}{v.Dest, v.Alt, v.Title, v.Start, v.End})
			v.Element.Style(style.Dynamic(func() style.Attr {
				w, h := v.Size()
				if w <= 0 || h <= 0 {
					return style.Attr{}
				}
				if strings.HasSuffix(v.Alt, "|300") {
					return style.Width(300)
				}
				const maxH = 400
				if h > maxH {
					return style.Width(maxH * w / h)
				}
				return style.Attr{}
			}))
			alt := v.Alt
			v.Element.PopoverMenu(func(m *ui.Menu) {
				m.Item("Resize " + alt).OnClick(func() { picked = alt })
			})
		},
	}
	o.SetImage("img:tall", tall)
	o.SetImage("img:wide", wide)
	const src = "intro\n![Tall|cap](img:tall \"Tall tip\")\n\n![Wide|300](img:wide)\n\n![Pending|300](img:missing)\n\ninline ![Mid|300](img:wide) text\n"
	tt := ui.NewTester(func() { View(src, o) }, 600, 1200)
	tt.Frame()

	if len(seen) != 2 {
		t.Fatalf("Image hook saw %d images, want 2: %+v", len(seen), seen)
	}
	for _, s := range seen {
		got := src[s.start:s.end]
		if !strings.HasPrefix(got, "![") || !strings.Contains(got, s.dest) {
			t.Errorf("source slice [%d:%d] = %q does not match dest %q", s.start, s.end, got, s.dest)
		}
	}
	if seen[0].title != "Tall tip" || seen[0].alt != "Tall|cap" {
		t.Errorf("first image metadata = %+v", seen[0])
	}

	// Tall 800×1600 capped to height 400 -> 200×400, labeled "Tall" (not "Tall|cap").
	tallImg, ok := accessNamed(tt, ui.RoleImage, "Tall")
	if !ok {
		t.Fatalf("no loaded image labeled Tall: %+v", tt.AccessAll())
	}
	if math.Abs(tallImg.Bounds.W-200) > 0.5 || math.Abs(tallImg.Bounds.H-400) > 0.5 {
		t.Errorf("capped tall image = %.1f×%.1f, want 200×400", tallImg.Bounds.W, tallImg.Bounds.H)
	}

	// Wide 1600×800 given width 300 -> 300×150, labeled "Wide".
	wideImg, ok := accessNamed(tt, ui.RoleImage, "Wide")
	if !ok {
		t.Fatalf("no loaded image labeled Wide")
	}
	if math.Abs(wideImg.Bounds.W-300) > 0.5 || math.Abs(wideImg.Bounds.H-150) > 0.5 {
		t.Errorf("explicit-width image = %.1f×%.1f, want 300×150", wideImg.Bounds.W, wideImg.Bounds.H)
	}

	// Unloaded placeholder and inline image both use ImageAlt.
	if !tt.HasText("Pending") || tt.HasText("Pending|300") {
		t.Errorf("placeholder text did not use ImageAlt: %q", tt.Texts())
	}
	if !tt.HasText("inline [Mid] text") || tt.HasText("Mid|300") {
		t.Errorf("inline image text did not use ImageAlt: %q", tt.Texts())
	}

	// Right-clicking the wide image opens the context menu attached by Options.Image.
	pt := ui.Point{X: float32(wideImg.Bounds.X + wideImg.Bounds.W/2), Y: float32(wideImg.Bounds.Y + wideImg.Bounds.H/2)}
	tt.RightClickAt(pt)
	tt.Frame()
	if err := tt.Click("Resize Wide|300"); err != nil {
		t.Fatalf("context menu item click failed: %v (texts %q)", err, tt.Texts())
	}
	if picked != "Wide|300" {
		t.Errorf("menu action picked = %q, want Wide|300", picked)
	}

	// Touch long-press on the image opens the same PopoverMenu.
	picked = ""
	tt.FingerDown(pt)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(pt)
	tt.Frame()
	if err := tt.Click("Resize Wide|300"); err != nil {
		t.Fatalf("long-press context menu item click failed: %v (texts %q)", err, tt.Texts())
	}
	if picked != "Wide|300" {
		t.Errorf("long-press menu action picked = %q, want Wide|300", picked)
	}

	// Copying inline image text as Markdown keeps the original alt suffix.
	if r, ok := tt.Find("inline [Mid] text"); ok {
		tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
		tt.Command("selectAll")
		tt.Command("copy")
		if md, err := tt.ClipboardData().Read(transfer.Markdown); err != nil || !strings.Contains(string(md), "![Mid|300](img:wide)") {
			t.Errorf("copied Markdown = %q (%v), want original ![Mid|300](img:wide)", md, err)
		}
	} else {
		t.Fatalf("could not find inline image paragraph")
	}

	// Replacing the image via SetImage updates its size dynamically through v.Size().
	o.SetImage("img:tall", ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 120, 80))))
	tt.Frame()
	if resized, ok := accessNamed(tt, ui.RoleImage, "Tall"); !ok || math.Abs(resized.Bounds.W-120) > 0.5 || math.Abs(resized.Bounds.H-80) > 0.5 {
		t.Errorf("after SetImage to 120×80, Tall = %+v (%v), want 120×80", resized.Bounds, ok)
	}

	// Explicit width 300 in a narrower 200-wide view narrows to 200×100.
	narrow := ui.NewTester(func() { View("![Wide|300](img:wide)\n", o) }, 200, 400)
	narrow.Frame()
	nImg, ok := accessNamed(narrow, ui.RoleImage, "Wide")
	if !ok {
		t.Fatalf("no Wide image in narrow view")
	}
	if math.Abs(nImg.Bounds.W-200) > 0.5 || math.Abs(nImg.Bounds.H-100) > 0.5 {
		t.Errorf("narrowed image = %.1f×%.1f, want 200×100", nImg.Bounds.W, nImg.Bounds.H)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
