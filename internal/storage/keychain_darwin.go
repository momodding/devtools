//go:build darwin

package storage

import (
	"errors"
	"os/exec"
	"strings"
)

func keychainSave(service, account string, secret []byte) error {
	_ = exec.Command("security", "delete-generic-password", "-a", account, "-s", service).Run()
	return exec.Command("security", "add-generic-password", "-a", account, "-s", service, "-w", string(secret), "-U").Run()
}

func keychainLoad(service, account string) ([]byte, error) {
	out, err := exec.Command("security", "find-generic-password", "-a", account, "-s", service, "-w").Output()
	if err != nil {
		return nil, err
	}
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return out, nil
}

func keychainDelete(service, account string) error {
	out, err := exec.Command("security", "delete-generic-password", "-a", account, "-s", service).CombinedOutput()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if exitErr.ExitCode() == 44 || strings.Contains(strings.ToLower(string(out)), "could not be found in the keychain") {
			return nil
		}
	}
	return err
}
