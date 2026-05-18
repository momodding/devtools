package ssh

import (
	"reflect"
	"strings"
	"testing"

	"devtools-wails/internal/model"
)

func TestBuildArgv(t *testing.T) {
	c := model.SshConfig{User: "u", Host: "h", Port: 2222, IdentityFile: "/tmp/key file", ExtraArgs: "-L 80:localhost:80"}
	argv := BuildArgv(c)
	want := []string{"ssh", "-p", "2222", "-i", "/tmp/key file", "u@h", "-L", "80:localhost:80"}
	if !reflect.DeepEqual(argv, want) {
		t.Fatalf("argv mismatch: %#v", argv)
	}
}

func TestBuildTerminalHelperCommandEscapes(t *testing.T) {
	got := BuildTerminalHelperCommand("/Applications/Dev Tools.app/Contents/MacOS/DevTools", "cfg id")
	if !strings.Contains(got, "ssh-connect") || !strings.Contains(got, "'cfg id'") {
		t.Fatalf("unexpected helper command: %q", got)
	}
}

func TestBuildExpectScriptContainsPromptHandlers(t *testing.T) {
	script := BuildExpectScript()
	checks := []string{
		"continue connecting",
		"enter passphrase for key",
		"password",
		"interact",
	}
	for _, check := range checks {
		if !strings.Contains(strings.ToLower(script), strings.ToLower(check)) {
			t.Fatalf("script missing %q", check)
		}
	}
}

func TestValidateConfig(t *testing.T) {
	if err := ValidateConfig(model.SshConfig{ID: "id", Host: "host", User: "user", Port: 22}); err != nil {
		t.Fatalf("expected valid config: %v", err)
	}
	if err := ValidateConfig(model.SshConfig{}); err == nil {
		t.Fatal("expected validation error")
	}
}
