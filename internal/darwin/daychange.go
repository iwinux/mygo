//go:build darwin && !ios

package darwin

import "github.com/egoist/mygo/internal/localzone"

const (
	dayChangedNotification   = "NSCalendarDayChangedNotification"
	clockChangedNotification = "NSSystemClockDidChangeNotification"
	zoneChangedNotification  = "NSSystemTimeZoneDidChangeNotification"
)

// observeDayChanges has the delegate told when the local day may have
// changed: at midnight (once, on waking, for a Mac asleep through it), as the
// clock is set, and as the zone changes. It is registered with the app, not
// with the first listener, so that nothing is missed between Run and a
// listener; with no window the app still runs and is told as macOS delivers it.
func observeDayChanges(delegate id) {
	center := send(class("NSNotificationCenter"), "defaultCenter")
	for _, name := range []string{dayChangedNotification, clockChangedNotification, zoneChangedNotification} {
		send(center, "addObserver:selector:name:object:", uintptr(delegate), uintptr(sel("mygoDayNotification:")), uintptr(foundationName(name)), 0)
	}
}

// foundationName is the name Foundation posts the notification constant name
// under: its value, which for the zone's is not its name
// ("kCFTimeZoneSystemTimeZoneDidChangeNotification").
func foundationName(name string) id {
	if n := constString(libFoundation, name); n != 0 {
		return n
	}
	return nsString(name)
}

// systemZoneName is the system's zone as it is now: Foundation caches it
// until told to read it again.
func systemZoneName() string {
	send(class("NSTimeZone"), "resetSystemTimeZone")
	return goString(send(send(class("NSTimeZone"), "systemTimeZone"), "name"))
}

// dayNotification is told on the thread that posted it, and hands the day
// event to the main thread. A new zone is time.Local before the listeners
// run, as on phones.
func (b *Backend) dayNotification(name string) {
	b.runOnMain(func() {
		if name == goString(foundationName(zoneChangedNotification)) {
			localzone.Set(systemZoneName())
		}
		b.h.DayChanged()
	})
}
