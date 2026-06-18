//go:build darwin && cgo

package qr

/*
#cgo LDFLAGS: -framework CoreGraphics
#include <CoreGraphics/CGWindow.h>
*/
import "C"

func ScreenCapturePermissionGranted() bool {
	return bool(C.CGPreflightScreenCaptureAccess())
}
