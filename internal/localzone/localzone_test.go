package localzone

import (
	"testing"
	"time"
)

// The zone named is time.Local, and what Go doesn't know of leaves it.
func TestSet(t *testing.T) {
	defer func(l *time.Location) { time.Local = l }(time.Local)
	Set("Asia/Tokyo")
	if name, off := time.Now().Zone(); name != "JST" || off != 9*3600 {
		t.Errorf("in Tokyo: %s %d", name, off)
	}
	Set("Nowhere/Land")
	Set("")
	if time.Local.String() != "Asia/Tokyo" {
		t.Errorf("after an unknown zone: %v", time.Local)
	}
}
