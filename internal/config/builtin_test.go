package config

import (
	"errors"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestValidateBuiltin(t *testing.T) {
	ok := [][]PackRef{
		{{Source: BuiltinSource}},
		{{Source: BuiltinSource}, {Source: "github.com/a/b", Ref: "v1.0.0"}},
	}
	for _, packs := range ok {
		if err := (&Config{Schema: Schema, Packs: packs}).Validate(); err != nil {
			t.Errorf("%v: unexpected error %v", packs, err)
		}
	}
	bad := []struct {
		name  string
		packs []PackRef
		want  string
	}{
		{"ref", []PackRef{{Source: BuiltinSource, Ref: "v1"}}, `builtin:esc takes no "ref"`},
		{"trust", []PackRef{{Source: BuiltinSource, Trust: "unsigned"}}, `builtin:esc takes no "trust"`},
		{"twice", []PackRef{{Source: BuiltinSource}, {Source: BuiltinSource}}, "listed more than once"},
		{"other", []PackRef{{Source: "builtin:other"}}, "unknown built-in source"},
		{"case", []PackRef{{Source: "Builtin:esc"}}, "unknown built-in source"},
		{"empty", []PackRef{{Source: "builtin:"}}, "unknown built-in source"},
	}
	for _, c := range bad {
		err := (&Config{Schema: Schema, Packs: c.packs}).Validate()
		if err == nil || !errors.Is(err, esc.ErrConfig) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want ErrConfig containing %q", c.name, err, c.want)
		}
	}
}

func TestEncodeBuiltinHasNoRef(t *testing.T) {
	out, err := (&Config{Schema: Schema, Packs: []PackRef{{Source: BuiltinSource}}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"ref"`) {
		t.Errorf("builtin entry encodes a ref key:\n%s", out)
	}
	out, err = (&Config{Schema: Schema, Packs: []PackRef{{Source: "github.com/a/b", Ref: "v1.0.0"}}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"ref": "v1.0.0"`) {
		t.Errorf("git pack lost its ref:\n%s", out)
	}
}
