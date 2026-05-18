//go:build darwin

package storage

import (
	"os/exec"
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
	return exec.Command("security", "delete-generic-password", "-a", account, "-s", service).Run()
}
