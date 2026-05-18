//go:build darwin

package storage

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const launchLabel = "dev.omp.devtools"

func LaunchAtLoginEnabled() bool {
	h, _ := os.UserHomeDir()
	_, err := os.Stat(filepath.Join(h, "Library", "LaunchAgents", launchLabel+".plist"))
	return err == nil
}

func SetLaunchAtLogin(enabled bool) error {
	h, _ := os.UserHomeDir()
	p := filepath.Join(h, "Library", "LaunchAgents", launchLabel+".plist")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if !enabled {
		_ = exec.Command("launchctl", "bootout", "gui/"+fmt.Sprint(os.Getuid()), p).Run()
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) { return err }
		return nil
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>Label</key><string>` + launchLabel + `</string><key>ProgramArguments</key><array><string>/usr/bin/open</string><string>-b</string><string>` + launchLabel + `</string></array><key>RunAtLoad</key><true/></dict></plist>`
	if err := os.WriteFile(p, []byte(plist), 0o644); err != nil { return err }
	_ = exec.Command("launchctl", "bootstrap", "gui/"+fmt.Sprint(os.Getuid()), p).Run()
	return nil
}
