package testgit

import (
	"os/exec"
	"strings"
	"testing"
)

func TestQuietMergesExistingEntries(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "user.name")
	t.Setenv("GIT_CONFIG_VALUE_0", "Kept")
	t.Setenv("GIT_CONFIG_KEY_1", "")
	t.Setenv("GIT_CONFIG_VALUE_1", "")
	t.Setenv("GIT_CONFIG_KEY_2", "")
	t.Setenv("GIT_CONFIG_VALUE_2", "")
	if err := Quiet(); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"user.name": "Kept", "maintenance.auto": "false", "gc.auto": "0"} {
		out, err := exec.Command("git", "config", "--get", key).Output()
		if err != nil {
			t.Fatalf("git config --get %s: %v", key, err)
		}
		if got := strings.TrimSpace(string(out)); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
