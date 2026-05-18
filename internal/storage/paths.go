package storage

import (
	"os"
	"path/filepath"
)

var appSupportDirFunc = func() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "DevTools")
}

func AppSupportDir() string { return appSupportDirFunc() }

func ensureDir() error { return os.MkdirAll(AppSupportDir(), 0o755) }
