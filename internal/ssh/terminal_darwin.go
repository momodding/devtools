//go:build darwin

package ssh

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"devtools-wails/internal/model"
)

func Launch(c model.SshConfig, helperCommand string) error {
	switch c.Terminal {
	case "", model.TerminalApp:
		return launchTerminalApp(helperCommand)
	case model.ITerm2:
		return runOSA(`tell application "iTerm" to activate`)
	case model.Warp:
		return exec.Command("open", "-a", "Warp").Start()
	case model.Ghostty:
		return exec.Command("/Applications/Ghostty.app/Contents/MacOS/ghostty", "-e", "sh", "-lc", helperCommand).Start()
	case model.Alacritty:
		return exec.Command("/Applications/Alacritty.app/Contents/MacOS/alacritty", "-e", "sh", "-lc", helperCommand).Start()
	case model.Kitty:
		return exec.Command("/Applications/kitty.app/Contents/MacOS/kitty", "-e", "sh", "-lc", helperCommand).Start()
	default:
		return errors.New("unsupported terminal")
	}
}

func launchTerminalApp(helperCommand string) error {
	quoted := esc(helperCommand)
	script := `
tell application "Terminal"
	if not running then
		activate
		do script "` + quoted + `"
		return
	end if
	if (count of windows) = 0 then
		activate
		do script "` + quoted + `"
		return
	end if
	activate
end tell
tell application "System Events"
	if UI elements enabled is false then
		error "Terminal new-tab automation requires Accessibility permission for DevTools."
	end if
	keystroke "t" using command down
	delay 0.15
	keystroke "` + escForKeystroke(helperCommand) + `"
	key code 36
end tell`
	err := runOSA(script)
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "Accessibility permission") || strings.Contains(msg, "Not authorised") || strings.Contains(msg, "1743") {
		return fmt.Errorf("failed to open Terminal tab: grant Accessibility permission to DevTools in System Settings > Privacy & Security > Accessibility")
	}
	return err
}

func runOSA(script string) error { return exec.Command("osascript", "-e", script).Run() }
func esc(s string) string        { return strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(s) }
func escForKeystroke(s string) string {
	return strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", " ").Replace(s)
}
