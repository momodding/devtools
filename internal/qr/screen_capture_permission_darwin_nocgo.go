//go:build darwin && !cgo

package qr

func ScreenCapturePermissionGranted() bool {
	return false
}
