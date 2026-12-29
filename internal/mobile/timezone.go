package mobile

import (
	"github.com/egoist/mygo/internal/localzone"
	"github.com/egoist/mygo/internal/mobile/wire"
)

// Go finds no local time zone on phones, whose /etc/localtime it can't reach
// or doesn't look at, and has every time in UTC: time.Local comes from the
// host, and follows it as the phone changes zone. Go's own files of zones
// aren't there either (timezone_phone.go embeds them). localzone.Set makes the
// phone's zone time.Local.

// askTimeZone sets the zone before the app's main function runs, on the
// thread that starts Go. The host may answer on any thread.
func askTimeZone(h interface{ callHere(msg []byte) []byte }) {
	var w wire.Writer
	(&wire.TimeZone{}).Encode(&w)
	var r wire.TimeZoneReply
	r.Decode(&wire.Reader{Buf: h.callHere(w.Buf)})
	localzone.Set(r.ID)
}
