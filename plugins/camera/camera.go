// Package camera shows what a phone's camera sees in a window's native UI, and
// takes photos and reads the QR codes it sees: AVCaptureSession on iOS, CameraX
// on Android (with ZXing for the codes). For a photo in the system's own camera
// screen, use package imagepicker: it needs no permission.
//
//	cam, err := camera.New(win, camera.Options{})
//	...
//	ui.WebView(cam).Style(s.Width(s.Fill), s.Height(s.Fill)) // in the view; what it draws after shows over the preview
//	path, err := cam.TakePhoto(ctx)
//
// To scan a QR code, as an app imports a link or a key shown on another screen:
//
//	cam, err := camera.New(win, camera.Options{OnCode: func(code camera.Code) {
//		link = code.Text
//		win.Update(func() {})
//	}})
//
// To hear why the camera's preview could not start, as when the person denied
// the camera or the device has none:
//
//	cam, err := camera.New(win, camera.Options{OnError: func(err error) {
//		if errors.Is(err, camera.ErrPermission) {
//			// ask for the permission in the system's settings
//		}
//	}})
//
// To read the QR codes in an image, a screenshot, a photo the user picked or
// one pasted, on phones and on macOS, with no camera:
//
//	codes, err := camera.ReadCodes(ctx, png)
//
// The preview shows under the content, as a web view does. On desktops and in
// browsers New reports errors.ErrUnsupported; so does ReadCodes on Windows,
// Linux and in browsers.
package camera

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

const pluginID = "camera"

// ErrPermission is what OnError wraps when the app may not use the camera: the
// person denied the camera permission, or the system's policy does not allow
// it.
var ErrPermission = errors.New("camera: permission denied")

// ErrNoCamera is what OnError wraps when the device has no camera, or the
// camera asked for cannot be opened, as when another app holds it.
var ErrNoCamera = errors.New("camera: no camera")

// Options are which camera shows, what it reads, and where its failures go.
type Options struct {
	// Front chooses the camera on the screen's side.
	Front bool
	// OnCode, when set, is called on the main thread with each QR code that
	// comes into the camera's view: once while it stays in view, as several
	// codes in view are told once each. A code read again after it was out of
	// view for a second is told again.
	OnCode func(Code)
	// OnError, when set, is called on the main thread with why the camera's
	// preview could not start: a denied permission wraps ErrPermission, no
	// camera or one that cannot be opened wraps ErrNoCamera, and another
	// failure is a *mygo.NativeError. Errors wrapping a sentinel keep the
	// native error too, for errors.Is and errors.As.
	OnError func(error)
}

// Code is a QR code the camera saw, or ReadCodes read.
type Code struct {
	// Text is what the code holds.
	Text string
}

// Camera is a preview of a camera, which takes photos. Show it with ui.WebView.
type Camera struct {
	view *mygo.PluginView
	offs []func()
}

// New asks the user for the camera, the first time, and makes its preview in a
// window showing native UI.
func New(w *mygo.Window, o Options) (*Camera, error) {
	v, err := mygo.NewPluginView(w, "camera", map[string]any{"front": o.Front, "codes": o.OnCode != nil})
	if err != nil {
		return nil, err
	}
	c := &Camera{view: v}
	if o.OnCode != nil {
		off := mygo.Native(pluginID).On("code", func(data []byte) {
			cameraEvent(int64(v.ID), "code", data, o.OnCode, nil)
		})
		c.offs = append(c.offs, off)
	}
	if o.OnError != nil {
		off := mygo.Native(pluginID).On("error", func(data []byte) {
			cameraEvent(int64(v.ID), "error", data, nil, o.OnError)
		})
		c.offs = append(c.offs, off)
	}
	return c, nil
}

// cameraEvent delivers an event of the camera's native code to the callbacks of
// the view with id, and reports whether it was one: a code's text, or why the
// preview could not start.
func cameraEvent(id int64, name string, data []byte, onCode func(Code), onError func(error)) bool {
	var e struct {
		ID      int64  `json:"id"`
		Text    string `json:"text"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &e) != nil || e.ID != id {
		return false
	}
	switch name {
	case "code":
		if onCode == nil {
			return false
		}
		onCode(Code{Text: e.Text})
		return true
	case "error":
		if onError == nil {
			return false
		}
		onError(cameraError(e.Code, e.Message))
		return true
	}
	return false
}

// cameraError is the error OnError gives for a failure the native code reports
// with code and message: a denied permission or a camera that cannot start
// wraps its sentinel, and another failure stays a *mygo.NativeError. Both keep
// the native code and message.
func cameraError(code, message string) error {
	n := &mygo.NativeError{Code: code, Message: message}
	switch code {
	case "Permission":
		return fmt.Errorf("%w: %w", ErrPermission, n)
	case "NoCamera":
		return fmt.Errorf("%w: %w", ErrNoCamera, n)
	}
	return n
}

// SurfaceWebView gives package ui the view to show.
func (c *Camera) SurfaceWebView(conn *surface.Conn) platform.WebView {
	return c.view.SurfaceWebView(conn)
}

// TakePhoto takes a photo and returns the path of its JPEG in the app's
// temporary directory.
func (c *Camera) TakePhoto(ctx context.Context) (string, error) {
	var r struct {
		Path string `json:"path"`
	}
	err := mygo.Native(pluginID).Call(ctx, "takePhoto", map[string]any{"id": c.view.ID}, &r)
	return r.Path, err
}

// Destroy stops the camera and takes its preview away.
func (c *Camera) Destroy() {
	for _, off := range c.offs {
		off()
	}
	c.offs = nil
	go mygo.Native(pluginID).Call(context.Background(), "dispose", map[string]any{"id": c.view.ID}, nil)
	c.view.Destroy()
}
