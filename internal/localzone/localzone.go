// Package localzone sets the zone Go reads times in, for the systems where Go
// does not find the system's zone again after it changed: phones, which Go
// can't read it from at all, and a Mac that stays running while its zone is
// changed.
package localzone

import "time"

// Set makes the zone named by id, as "Asia/Shanghai", time.Local. What Go
// doesn't know stays as it was.
//
// The write is a data race by Go's detector, taken on purpose: it is one
// pointer, so a reader sees the old zone or the new one, both whole, and a
// zone kept beside time.Local would have to be passed to every reader.
func Set(id string) {
	if id == "" {
		return
	}
	if loc, err := time.LoadLocation(id); err == nil {
		time.Local = loc
	}
}
