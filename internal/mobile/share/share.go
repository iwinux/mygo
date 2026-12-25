// Package share connects the app's listener to Android's share events.
package share

import (
	"sync/atomic"

	"github.com/egoist/mygo/internal/mobile/wire"
)

var handler atomic.Pointer[func([]byte)]

// FileError describes a shared file that could not be copied.
type FileError struct {
	Name  string
	Error string
}

// Event is the decoded payload of a wire.OpenShareEvent.
type Event struct {
	Subject    string
	Text       string
	URL        string
	Files      []string
	FileErrors []FileError
}

// Listen registers the decoder before the app or its host needs to be ready.
// Apps that never listen don't link the decoder.
func Listen(fn func(Event)) {
	handle := func(buf []byte) {
		var e wire.OpenShareEvent
		e.Decode(&wire.Reader{Buf: buf})
		var fileErrors []FileError
		if n := max(len(e.FileErrorNames), len(e.FileErrorMessages)); n > 0 {
			fileErrors = make([]FileError, n)
			for i := range n {
				if i < len(e.FileErrorNames) {
					fileErrors[i].Name = e.FileErrorNames[i]
				}
				if i < len(e.FileErrorMessages) {
					fileErrors[i].Error = e.FileErrorMessages[i]
				}
			}
		}
		fn(Event{
			Subject:    e.Subject,
			Text:       e.Text,
			URL:        e.URL,
			Files:      e.Files,
			FileErrors: fileErrors,
		})
	}
	handler.Store(&handle)
}

// Handle delivers a share on the app's main thread.
func Handle(buf []byte) {
	if fn := handler.Load(); fn != nil {
		(*fn)(buf)
	}
}
