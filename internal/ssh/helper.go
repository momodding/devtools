package ssh

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"devtools-wails/internal/model"
)

func DetectMissingDependencies(lookPath func(string) (string, error)) []string {
	missing := make([]string, 0, 2)
	if _, err := lookPath("ssh"); err != nil {
		missing = append(missing, "ssh")
	}
	if _, err := lookPath("expect"); err != nil {
		missing = append(missing, "expect")
	}
	return missing
}

func RunExpectSession(c model.SshConfig) error {
	argv := BuildArgv(c)
	cmd := exec.Command("expect", "-c", BuildExpectScript())
	cmd.Env = append(os.Environ(),
		"DEVTOOLS_SSH_ARGV="+joinArgvForEnv(argv),
		"DEVTOOLS_SSH_PASSWORD="+c.Password,
		"DEVTOOLS_SSH_IDENTITY_PASSPHRASE="+c.IdentityPassphrase,
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			switch exitErr.ExitCode() {
			case 3:
				return fmt.Errorf("identity passphrase required but not saved")
			case 4:
				return fmt.Errorf("password required but not saved")
			case 5:
				return fmt.Errorf("ssh prompt timeout")
			}
			return buildMissingSecretError(string(exitErr.Stderr))
		}
		return err
	}
	return nil
}

func ValidateConfig(c model.SshConfig) error {
	if strings.TrimSpace(c.ID) == "" {
		return fmt.Errorf("ssh config id is required")
	}
	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("ssh config host is required")
	}
	if strings.TrimSpace(c.User) == "" {
		return fmt.Errorf("ssh config user is required")
	}
	if c.Port <= 0 {
		return fmt.Errorf("ssh config port is invalid")
	}
	return nil
}
