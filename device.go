package mygo

import (
	"net/url"
	"strings"
	"sync"
	"unicode"

	"github.com/egoist/mygo/internal/mobile/share"
	"github.com/egoist/mygo/internal/platform"
)

// What a device held in the hand has that a computer does not. On desktops
// and in browsers these do nothing, or report errors.ErrUnsupported.

func device() (platform.DeviceBackend, bool) {
	d, ok := backend().(platform.DeviceBackend)
	return d, ok
}

// HapticsModule plays the feel of what happens on a phone's screen. Use the
// Haptics singleton.
type HapticsModule struct{}

// Haptics plays the feel of what happens on a phone's screen: UIKit's
// feedback generators on iOS, and on Android the system's haptic constants,
// as the user's settings allow. Desktops have none.
var Haptics = &HapticsModule{}

func (*HapticsModule) play(kind string) {
	App.WhenReady(func() {
		if d, ok := device(); ok {
			d.Haptic(kind)
		}
	})
}

// Selection plays the tick of a choice changing, as a picker's wheel.
func (h *HapticsModule) Selection() { h.play("selection") }

// Light, Medium and Heavy play the impact of a thing of that weight, as a
// button or something that lands.
func (h *HapticsModule) Light()  { h.play("light") }
func (h *HapticsModule) Medium() { h.play("medium") }
func (h *HapticsModule) Heavy()  { h.play("heavy") }

// Success, Warning and Error play how a task ended.
func (h *HapticsModule) Success() { h.play("success") }
func (h *HapticsModule) Warning() { h.play("warning") }
func (h *HapticsModule) Error()   { h.play("error") }

// BarStyle is the color of the icons of the system's bars.
type BarStyle string

const (
	// BarStyleAuto follows the appearance: dark icons in light mode.
	BarStyleAuto BarStyle = "auto"
	// BarStyleLight draws light icons, for dark content under them.
	BarStyleLight BarStyle = "light"
	// BarStyleDark draws dark icons, for light content under them.
	BarStyleDark BarStyle = "dark"
)

// SystemBarsModule styles and hides the bars the system draws over a phone's
// screen. Use the SystemBars singleton.
type SystemBarsModule struct {
	style  BarStyle
	hidden bool
}

// SystemBars styles and hides the bars the system draws over a phone's
// screen: the status bar, and Android's navigation bar. Desktops have none.
var SystemBars = &SystemBarsModule{style: BarStyleAuto}

func (s *SystemBarsModule) apply() {
	if d, ok := device(); ok {
		d.SetSystemBars(string(s.style), s.hidden)
	}
}

// SetStyle sets the color of the bars' icons, for what the app draws under
// them.
func (s *SystemBarsModule) SetStyle(style BarStyle) {
	App.WhenReady(func() {
		s.style = style
		s.apply()
	})
}

// SetHidden hides the bars, as a video or a game fills the screen: a swipe
// from the edge brings them back for a moment.
func (s *SystemBarsModule) SetHidden(hidden bool) {
	App.WhenReady(func() {
		s.hidden = hidden
		s.apply()
	})
}

// Orientation is a way the screen may be held, or several combined.
type Orientation uint32

// The orientations of a screen.
const (
	OrientationPortrait           = Orientation(platform.OrientationPortrait)
	OrientationPortraitUpsideDown = Orientation(platform.OrientationPortraitUpsideDown)
	OrientationLandscapeLeft      = Orientation(platform.OrientationLandscapeLeft)
	OrientationLandscapeRight     = Orientation(platform.OrientationLandscapeRight)
	// OrientationLandscape is either way on its side.
	OrientationLandscape = OrientationLandscapeLeft | OrientationLandscapeRight
	// OrientationAny lets the system turn the screen as it likes.
	OrientationAny Orientation = 0
)

// SetOrientations limits how a phone's screen may turn, as a game holds it on
// its side: from now on, whatever the app's configuration says. Desktops
// ignore it.
func SetOrientations(o Orientation) {
	App.WhenReady(func() {
		if d, ok := device(); ok {
			d.SetOrientations(uint32(o))
		}
	})
}

// ShareFileError reports a file in an [IncomingShare] that could not be
// delivered (for example, because copying failed or because its MIME type
// matched neither android.receiveSharedFiles nor fileAssociations).
type ShareFileError struct {
	// Name is the file's display name from the provider, or a fallback
	// when the provider reported none.
	Name string
	// Error describes why the file could not be delivered.
	Error string
}

// IncomingShare is the content Android sent to [Application.OnOpenShare].
type IncomingShare struct {
	// Subject is the share's subject from EXTRA_SUBJECT, falling back to
	// EXTRA_TITLE, trimmed of surrounding space.
	Subject string
	// Text is the original text, including any link in it.
	Text string
	// URL is the shared HTTP or HTTPS link, or Text trimmed of surrounding
	// space if the whole text is such a link.
	URL string
	// Files are the local paths of shared files copied into the app's cache
	// for MIME types declared in android.receiveSharedFiles. The copies live
	// in the app's cache: MyGo removes them at the next app start and Android
	// may clear them earlier under storage pressure, so copy anything the app
	// needs to keep.
	Files []string
	// FileErrors reports any shared files matching android.receiveSharedFiles
	// that could not be copied, and, when android.receiveSharedFiles is set,
	// any shared files whose MIME type matches neither
	// android.receiveSharedFiles nor fileAssociations.
	FileErrors []ShareFileError
}

var openShares struct {
	once sync.Once
	listeners[func(IncomingShare)]
}

// OnOpenShare receives text, links and files shared with the app on Android.
// Set android.receiveSharedText for text/plain or android.receiveSharedFiles
// for file MIME types (such as "image/*"). Register before Run to receive a
// share that launched the app, even while a ready callback runs a dialog.
// Files matching android.receiveSharedFiles arrive in the same IncomingShare
// once copied; files shared through fileAssociations still reach
// [Application.OnOpenFile] separately.
func (a *Application) OnOpenShare(fn func(IncomingShare)) (off func()) {
	off = openShares.add(fn, false)
	openShares.once.Do(func() {
		share.Listen(openShare)
	})
	return off
}

func openShare(ev share.Event) {
	subject := strings.TrimSpace(ev.Subject)
	link := sharedLink(ev.URL)
	if link == "" {
		link = sharedLink(ev.Text)
	}
	var files []string
	if len(ev.Files) > 0 {
		files = ev.Files
	}
	var fileErrors []ShareFileError
	if len(ev.FileErrors) > 0 {
		fileErrors = make([]ShareFileError, len(ev.FileErrors))
		for i, fe := range ev.FileErrors {
			fileErrors[i] = ShareFileError{Name: fe.Name, Error: fe.Error}
		}
	}
	if subject != "" || link != "" || strings.TrimSpace(ev.Text) != "" || len(files) > 0 || len(fileErrors) > 0 {
		fire1(&openShares.listeners, IncomingShare{
			Subject:    subject,
			Text:       ev.Text,
			URL:        link,
			Files:      files,
			FileErrors: fileErrors,
		})
	}
}

// A link in a sentence stays text. Only a complete web URL is also a link.
func sharedLink(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ""
	}
	return s
}

// BatteryStatus is the state of a device's battery.
type BatteryStatus struct {
	// Level is from 0 to 1, or negative where it is not known, as on
	// computers.
	Level float64
	// Charging is true while it is plugged in.
	Charging bool
	// LowPower is true in the system's low power mode: do less in the
	// background, and animate less.
	LowPower bool
}

// Battery tells the state of the battery, on phones and tablets.
func (p *PowerModule) Battery() BatteryStatus {
	needsApp("Power.Battery")
	return onMainValue(func() BatteryStatus {
		if d, ok := device(); ok {
			b := d.Battery()
			return BatteryStatus{Level: b.Level, Charging: b.Charging, LowPower: b.LowPower}
		}
		return BatteryStatus{Level: -1}
	})
}

// BarItem is a button at the end of a window's navigation bar (Window.Push),
// the system's own.
type BarItem struct {
	// Title names it, which shows where the system has no icon, and to
	// assistive technology.
	Title string
	// Symbol names an SF Symbol, which iOS draws.
	Symbol string
	// Icon is a PNG drawn as a template: Android's icon, and iOS's without a
	// Symbol.
	Icon []byte
	// OnClick runs on the main thread when it is tapped.
	OnClick func()
}

// SetBarItems sets the buttons at the end of w's navigation bar, on phones.
// Desktops have no such bar and ignore them. The buttons belong to w, so
// when a router shows its pages in the system stack they stay across pages
// until replaced or cleared.
func SetBarItems(w *Window, items ...BarItem) {
	onMain(func() {
		d, ok := device()
		if !ok || w.native == nil {
			return
		}
		out := make([]platform.BarItem, len(items))
		for i, it := range items {
			out[i] = platform.BarItem{Title: it.Title, Symbol: it.Symbol, Icon: it.Icon, OnClick: it.OnClick}
		}
		d.SetBarItems(w.native, out)
	})
}
