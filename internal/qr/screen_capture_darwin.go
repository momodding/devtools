//go:build darwin

package qr

import (
	"fmt"
	"os"
	"os/exec"
)

func CaptureInteractiveToTemp() (string, error) {
	f, err := os.CreateTemp("", "devtools-qr-*.png")
	if err != nil { return "", err }
	path := f.Name()
	_ = f.Close()
	_ = os.Remove(path)
	cmd := exec.Command("/usr/sbin/screencapture", "-i", "-x", path)
	if err = cmd.Run(); err != nil { return "", err }
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 { return "", fmt.Errorf("capture canceled") }
	return path, nil
}
