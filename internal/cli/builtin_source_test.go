package cli

import (
	"bytes"
	"strings"
	"testing"
)

func builtinRepo(t *testing.T, packJSON string) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		".escapement/config.json": `{"schema":2,"packs":[` + packJSON + `]}`,
	})
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	return root
}

func errorKindOf(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(root, args, &out, &errb)
	body := errorBodyOf(t, decodeOnlyObject(t, out.String()))
	return code, body["kind"].(string), body["detail"].(string)
}

func TestStatusJSONBuiltinTrustIsConfigKind(t *testing.T) {
	root := builtinRepo(t, `{"source":"builtin:esc","trust":"unsigned"}`)
	code, kind, _ := errorKindOf(t, root, "status", "--json")
	if code != 2 || kind != "config" {
		t.Errorf("exit %d kind %s, want 2 config", code, kind)
	}
}

func TestStatusJSONUnknownBuiltinIsConfigKind(t *testing.T) {
	root := builtinRepo(t, `{"source":"builtin:foo"}`)
	code, kind, _ := errorKindOf(t, root, "status", "--json")
	if code != 2 || kind != "config" {
		t.Errorf("exit %d kind %s, want 2 config", code, kind)
	}
}

func TestUpdateBuiltinIsUsageExit4(t *testing.T) {
	root := builtinRepo(t, `{"source":"builtin:esc"}`)
	code, kind, _ := errorKindOf(t, root, "update", "--json", "--source", "builtin:esc", "--ref", "v1")
	if code != 4 || kind != "usage" {
		t.Errorf("exit %d kind %s, want 4 usage", code, kind)
	}
}

func TestPackAddSkillRefusesBuiltin(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // any git call fails loudly
	root := t.TempDir()
	// A valid pack, so only the builtin guard stands before git.
	writeFiles(t, root, map[string]string{
		"pack.json":  `{"schema":2,"name":"local","version":"0.0.1","rules":["rules/a.md"]}`,
		"rules/a.md": "## A\n",
	})
	var out, errb bytes.Buffer
	code := Run(root, []string{"pack", "add-skill", "builtin:esc"}, &out, &errb)
	if code != 2 {
		t.Errorf("exit %d, want 2; stderr:\n%s", code, errb.String())
	}
	s := errb.String()
	if !strings.Contains(s, "built into esc") {
		t.Errorf("stderr lacks the refusal text:\n%s", s)
	}
	if strings.Contains(s, "executable file not found") {
		t.Errorf("stderr shows a failed git exec, so git ran:\n%s", s)
	}
}
