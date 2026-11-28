package render

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestUnownedMCPServers(t *testing.T) {
	raw := []byte(`{"mcpServers":{"ours":{"command":"a"},"theirs":{"command":"b"},"also":{"command":"c"}}}`)
	got, err := UnownedMCPServers(raw, []string{"ours"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"also", "theirs"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	if got, err := UnownedMCPServers(nil, nil); err != nil || len(got) != 0 {
		t.Errorf("empty file: got %v err %v", got, err)
	}
}

func TestMergeMCPShapeMatrix(t *testing.T) {
	servers := map[string]map[string]any{"esc-tools": {"command": "esc-mcp"}}
	cases := []struct {
		name     string
		existing string
		wantErr  bool
	}{
		{"nil", "", false},
		{"whitespace-only", "\n  \n", false}, // FAILS pre-fix: json parse error on whitespace
		{"empty-object", "{}\n", false},
		{"user-server-preserved", `{"mcpServers":{"team-db":{"command":"db"}}}`, false},
		{"crlf-json", "{\r\n  \"mcpServers\": {}\r\n}\r\n", false},
		{"no-trailing-newline", `{"mcpServers":{}}`, false},
		{"invalid-json", "not json", true},
		{"mcpservers-not-object", `{"mcpServers": 3}`, true},
		{"name-squat", `{"mcpServers":{"esc-tools":{"command":"theirs"}}}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, keys, err := MergeMCP([]byte(tc.existing), servers, nil)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("unsupported shape must fail closed, got:\n%s", out)
				}
				return
			}
			if err != nil {
				t.Fatalf("MergeMCP: %v", err)
			}
			var doc map[string]any
			if err := json.Unmarshal(out, &doc); err != nil {
				t.Fatalf("output is not valid JSON: %v\n%s", err, out)
			}
			ms, ok := doc["mcpServers"].(map[string]any)
			if !ok {
				t.Fatalf("output mcpServers is not an object:\n%s", out)
			}
			if _, ok := ms["esc-tools"]; !ok {
				t.Errorf("owned server missing")
			}
			if tc.name == "user-server-preserved" {
				if _, ok := ms["team-db"]; !ok {
					t.Errorf("user's own server entry was dropped")
				}
			}
			// The subsequent sync: merging again over our own output must
			// be a byte-for-byte fixed point.
			again, _, err := MergeMCP(out, servers, keys)
			if err != nil {
				t.Fatalf("second merge (sync) errored: %v", err)
			}
			if !bytes.Equal(again, out) {
				t.Errorf("MergeMCP not idempotent:\nfirst  %s\nsecond %s", out, again)
			}
		})
	}
}

// The owned hash is recorded in every synced lockfile. Changing it for any
// ordinary document marks every synced repo as drifted, so these values are
// pinned. They were captured from the float64 reader before the readers
// moved to UseNumber. governed-service matches the hash in its lockfile.
func TestOwnedMCPHashUnchanged(t *testing.T) {
	gs, err := os.ReadFile("../../examples/governed-service/.mcp.json")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"governed-service":      "sha256:b5817aada177a43a2880791616237d1bfd80444e0832c250704e8d5162b628e7",
		"empty":                 "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
		"owned-missing":         "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
		"numbers":               "sha256:9b83de23c9dcbeaab6e2ce469c612bf88fb3278785c14700cc46b28b40062319",
		"strings":               "sha256:048a8726514dcc770f063994770984bcfc0d3436dd1d4700283cb5a6fcec73e7",
		"two-owned-and-unowned": "sha256:5ced19bc3fa8991930b8384ca20a0c6118d8d51103cf1361c3c9ee104ca52af9",
	}
	fixtures := mcpHashFixtures(gs)
	if len(fixtures) != len(want) {
		t.Fatalf("%d fixtures, %d pinned hashes", len(fixtures), len(want))
	}
	for _, c := range fixtures {
		got, err := OwnedMCPHash([]byte(c.doc), c.owned)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != want[c.name] {
			t.Errorf("%s: owned hash changed: got %s want %s", c.name, got, want[c.name])
		}
	}
}

// MergeMCP keeps a number literal it cannot represent as float64 (1e400)
// in an entry esc does not own. The readers that run after a sync must
// accept the same file, or status fails right after a successful sync.
func TestMCPReadersAcceptUnownedHugeNumber(t *testing.T) {
	servers := map[string]map[string]any{"ours": {"command": "x"}}
	merged, keys, err := MergeMCP([]byte(`{"mcpServers":{"team":{"n":1e400}}}`), servers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(merged, []byte("1e400")) {
		t.Fatalf("unowned literal not kept: %s", merged)
	}
	got, err := OwnedMCPHash(merged, keys)
	if err != nil {
		t.Fatalf("OwnedMCPHash: %v", err)
	}
	clean, _, err := MergeMCP(nil, servers, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := OwnedMCPHash(clean, keys)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("an unowned entry changed the owned hash: %s vs %s", got, want)
	}
	names, err := UnownedMCPServers(merged, keys)
	if err != nil {
		t.Fatalf("UnownedMCPServers: %v", err)
	}
	if !reflect.DeepEqual(names, []string{"team"}) {
		t.Errorf("unowned = %v", names)
	}
}

// The readers refuse trailing data, as the float64 decode they replaced did.
func TestMCPReadersRefuseTrailingData(t *testing.T) {
	doc := []byte(`{"mcpServers":{"ours":{"command":"x"}}} {}`)
	if _, err := OwnedMCPHash(doc, []string{"ours"}); err == nil {
		t.Error("OwnedMCPHash accepted trailing data")
	}
	if _, err := UnownedMCPServers(doc, []string{"ours"}); err == nil {
		t.Error("UnownedMCPServers accepted trailing data")
	}
}

// TestOwnedMCPHashWhitespaceIsEmpty: a whitespace-only .mcp.json hashes as
// an absent one, as MergeMCP treats it.
func TestOwnedMCPHashWhitespaceIsEmpty(t *testing.T) {
	empty, err := OwnedMCPHash(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := OwnedMCPHash([]byte(" \n"), nil)
	if err != nil || ws != empty {
		t.Fatalf("OwnedMCPHash(\" \\n\") = %q, %v; want %q", ws, err, empty)
	}
}
