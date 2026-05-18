package ssh

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"devtools-wails/internal/model"
)

var shellUnsafe = regexp.MustCompile(`[^A-Za-z0-9_@%+=:,./-]`)

func BuildArgv(c model.SshConfig) []string {
	argv := []string{"ssh"}
	if c.Port > 0 && c.Port != 22 {
		argv = append(argv, "-p", strconv.Itoa(c.Port))
	}
	if strings.TrimSpace(c.IdentityFile) != "" {
		argv = append(argv, "-i", c.IdentityFile)
	}
	argv = append(argv, strings.TrimSpace(c.User)+"@"+strings.TrimSpace(c.Host))
	if strings.TrimSpace(c.ExtraArgs) != "" {
		argv = append(argv, strings.Fields(c.ExtraArgs)...)
	}
	return argv
}

func BuildTerminalHelperCommand(appBinary, configID string) string {
	return shellEscape(appBinary) + " ssh-connect " + shellEscape(configID)
}

func BuildExpectScript() string {
	return strings.Join([]string{
		"set timeout -1",
		"set ssh_password [expr {[info exists env(DEVTOOLS_SSH_PASSWORD)] ? $env(DEVTOOLS_SSH_PASSWORD) : \"\"}]",
		"set identity_pass [expr {[info exists env(DEVTOOLS_SSH_IDENTITY_PASSPHRASE)] ? $env(DEVTOOLS_SSH_IDENTITY_PASSPHRASE) : \"\"}]",
		"set ssh_argv [split $env(DEVTOOLS_SSH_ARGV) \"\\x1f\"]",
		"if {[llength $ssh_argv] == 0} {",
		"  puts stderr \"missing ssh argv\"",
		"  exit 2",
		"}",
		"eval spawn -noecho -- $ssh_argv",
		"expect {",
		"  -re \"(?i)are you sure you want to continue connecting.*\" { send -- \"yes\\r\"; exp_continue }",
		"  -re \"(?i)enter passphrase for key.*:\" { if {$identity_pass eq \"\"} { puts stderr \"identity passphrase required but not saved\"; exit 3 }; send -- \"$identity_pass\\r\"; exp_continue }",
		"  -re \"(?i)(?:^|[^a-z])password(?: for .*?)?:\\s*$\" { if {$ssh_password eq \"\"} { puts stderr \"password required but not saved\"; exit 4 }; send -- \"$ssh_password\\r\"; exp_continue }",
		"  timeout { puts stderr \"ssh prompt timeout\"; exit 5 }",
		"  eof { catch wait result; exit [lindex $result 3] }",
		"}",
		"interact",
	}, "\n")
}

func shellEscape(s string) string {
	if s == "" {
		return "''"
	}
	if shellUnsafe.MatchString(s) {
		return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
	}
	return s
}

func joinArgvForEnv(argv []string) string { return strings.Join(argv, "\x1f") }

func buildMissingSecretError(stderr string) error {
	trimmed := strings.TrimSpace(stderr)
	if trimmed == "" {
		return fmt.Errorf("ssh automation failed")
	}
	return fmt.Errorf("ssh automation failed: %s", trimmed)
}
