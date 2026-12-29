//go:build darwin && !ios

package darwin

import (
	"testing"
	"time"
)

type dayTestHandler struct {
	observerTestAppHandler
	days int
}

func (h *dayTestHandler) DayChanged() { h.days++ }

// What the system posts about the day, the clock and the zone reaches the
// handler once each, on the main thread, though the center tells on the
// thread that posted it.
func TestDayNotificationsReachTheHandlerOnTheMainThread(t *testing.T) {
	load()
	ensureObserverClasses()

	h := &dayTestHandler{}
	b := New()
	b.h = h
	previous := theBackend
	theBackend = b
	delegate := alloc("MyGoAppDelegate")
	observeDayChanges(delegate)
	center := send(class("NSNotificationCenter"), "defaultCenter")
	t.Cleanup(func() {
		withPool(func() {
			send(center, "removeObserver:", uintptr(delegate))
			drainMainQueue()
			release(delegate)
		})
		theBackend = previous
	})

	for _, name := range []string{dayChangedNotification, clockChangedNotification} {
		before, told := pendingMainQueueLen(), h.days
		runOffMain(b, func() {
			// The names are the system's own: a constant posts the notification.
			send(center, "postNotificationName:object:", uintptr(foundationName(name)), 0)
		})
		if h.days != told || pendingMainQueueLen() != before+1 {
			t.Fatalf("%s: told off the main thread (days=%d, queued %d, was %d)", name, h.days, pendingMainQueueLen(), before)
		}
		withPool(drainMainQueue)
	}
	if h.days != 2 {
		t.Errorf("DayChanged told %d times, want 2", h.days)
	}
}

// The system's zone is read afresh, and is one Go can load.
func TestTheSystemZoneIsOneGoLoads(t *testing.T) {
	load()
	withPool(func() {
		name := systemZoneName()
		if _, err := time.LoadLocation(name); name == "" || err != nil {
			t.Errorf("system zone %q: %v", name, err)
		}
	})
}

// The zone notification the system posts makes the system's zone time.Local
// before the handler is told, whatever name Foundation posts it under.
func TestThePostedZoneNotificationSetsTimeLocalFirst(t *testing.T) {
	load()
	ensureObserverClasses()
	defer func(l *time.Location) { time.Local = l }(time.Local)

	h := &zoneTestHandler{}
	b := New()
	b.h = h
	previous := theBackend
	theBackend = b
	delegate := alloc("MyGoAppDelegate")
	observeDayChanges(delegate)
	center := send(class("NSNotificationCenter"), "defaultCenter")
	t.Cleanup(func() {
		withPool(func() {
			send(center, "removeObserver:", uintptr(delegate))
			drainMainQueue()
			release(delegate)
		})
		theBackend = previous
	})
	time.Local = time.FixedZone("Nowhere", 12345)

	runOffMain(b, func() {
		send(center, "postNotificationName:object:", uintptr(foundationName(zoneChangedNotification)), 0)
	})
	withPool(drainMainQueue)
	if h.local == "" || h.local == "Nowhere" {
		t.Errorf("time.Local was %q when DayChanged ran", h.local)
	}
}

type zoneTestHandler struct {
	dayTestHandler
	local string
}

func (h *zoneTestHandler) DayChanged() { h.local = time.Local.String() }
