package camera

import (
	"errors"
	"testing"

	"github.com/egoist/mygo"
)

// TestCameraEventDeliversItsViewCodesAndErrors checks the event JSON that
// CameraPlugin.kt and CameraPlugin.swift send: a code and why the preview could
// not start reach only the view they name, and their errors wrap the sentinels
// Go can tell apart while keeping the native error.
func TestCameraEventDeliversItsViewCodesAndErrors(t *testing.T) {
	var codes []Code
	var errs []error
	onCode := func(c Code) { codes = append(codes, c) }
	onError := func(err error) { errs = append(errs, err) }

	if !cameraEvent(7, "code", []byte(`{"id":7,"text":"pensieve://sync?url=x"}`), onCode, onError) {
		t.Fatal("the code event for its view was not delivered")
	}
	if len(codes) != 1 || codes[0].Text != "pensieve://sync?url=x" || len(errs) != 0 {
		t.Fatalf("after a code event: codes %+v, errors %v; want the code and no error", codes, errs)
	}
	// An event for another view and malformed JSON are not for view 7.
	codes = nil
	for _, data := range []string{`{"id":8,"text":"other view"}`, `not json`, `{}`} {
		if cameraEvent(7, "code", []byte(data), onCode, onError) {
			t.Errorf("code event %s was taken for view 7", data)
		}
	}
	if len(codes) != 0 {
		t.Fatalf("other views' codes reached view 7: %+v", codes)
	}

	if !cameraEvent(7, "error", []byte(`{"id":7,"code":"Permission","message":"the app may not use the camera"}`), onCode, onError) {
		t.Fatal("the Permission error event for its view was not delivered")
	}
	if len(errs) != 1 {
		t.Fatalf("errors after a Permission event = %v, want one", errs)
	}
	if err := errs[0]; !errors.Is(err, ErrPermission) || errors.Is(err, ErrNoCamera) {
		t.Errorf("a Permission error = %v, want ErrPermission alone", err)
	} else if n, ok := errors.AsType[*mygo.NativeError](err); !ok || n.Code != "Permission" || n.Message != "the app may not use the camera" {
		t.Errorf("a Permission error lost its native error: %v", err)
	}

	errs = nil
	if !cameraEvent(7, "error", []byte(`{"id":7,"code":"NoCamera","message":"no available camera can be selected"}`), nil, onError) {
		t.Fatal("the NoCamera error event for its view was not delivered")
	}
	if len(errs) != 1 || !errors.Is(errs[0], ErrNoCamera) || errors.Is(errs[0], ErrPermission) {
		t.Fatalf("a NoCamera error = %v, want ErrNoCamera alone", errs)
	} else if n, ok := errors.AsType[*mygo.NativeError](errs[0]); !ok || n.Code != "NoCamera" {
		t.Errorf("a NoCamera error lost its native error: %v", errs[0])
	}

	errs = nil
	if !cameraEvent(7, "error", []byte(`{"id":7,"code":"Failed","message":"no window to show the camera in"}`), nil, onError) {
		t.Fatal("the Failed error event for its view was not delivered")
	}
	if len(errs) != 1 {
		t.Fatalf("errors after a Failed event = %v, want one", errs)
	}
	if err := errs[0]; errors.Is(err, ErrPermission) || errors.Is(err, ErrNoCamera) {
		t.Errorf("a Failed error = %v, want no camera sentinel", err)
	} else if n, ok := errors.AsType[*mygo.NativeError](err); !ok || n.Code != "Failed" || n.Message != "no window to show the camera in" {
		t.Errorf("a Failed error = %v, want the native error kept", err)
	}

	errs = nil
	for _, data := range []string{`{"id":8,"code":"Permission","message":"other view"}`, `not json`} {
		if cameraEvent(7, "error", []byte(data), nil, onError) {
			t.Errorf("error event %s was taken for view 7", data)
		}
	}
	if len(errs) != 0 {
		t.Fatalf("other views' errors reached view 7: %v", errs)
	}
	if cameraEvent(7, "error", []byte(`{"id":7,"code":"Permission"}`), nil, nil) {
		t.Error("an error event with no OnError was reported as delivered")
	}
}
