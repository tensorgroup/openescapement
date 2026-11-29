package cli

import (
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: v}}, true
		}
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	for _, c := range []struct {
		name, stamped string
		read          func() (*debug.BuildInfo, bool)
		want          string
	}{
		{"stamped wins", "0.2.0", info("v9.9.9"), "0.2.0"},
		{"go install tag", devVersion, info("v0.3.0"), "0.3.0"},
		{"pseudo-version", devVersion, info("v0.1.1-0.20261127120000-abcdef123456"), "0.1.1-0.20261127120000-abcdef123456"},
		{"devel", devVersion, info("(devel)"), "(devel)"},
		{"empty", devVersion, info(""), "(devel)"},
		{"no build info", devVersion, none, "(devel)"},
	} {
		if got := resolveVersion(c.stamped, c.read); got != c.want {
			t.Errorf("%s: resolveVersion = %q, want %q", c.name, got, c.want)
		}
	}
}
