package render

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
)

var mcpSeeds = []string{
	"",
	"{}",
	"{}\n",
	"null",
	`{"mcpServers":{}}`,
	`{"mcpServers":{"u":{"command":"y","args":["a"]}}}`,
	`{"mcpServers":{"u":{"port":9007199254740992}},"other":1}`,
	`{"mcpServers":{"u":{"port":9007199254740993}}}`,
	"{\r\n  \"mcpServers\": {\"u\": {}}\r\n}\r\n",
}

// decodeOne decodes exactly one JSON value, keeping numbers exact.
func decodeOne(b []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return v, nil
}

func FuzzMergeMCP(f *testing.F) {
	must := map[string]bool{}
	for _, s := range mcpSeeds {
		f.Add(s, "owned")
		must[s+"\x00owned"] = true
	}
	f.Fuzz(func(t *testing.T, existing, owned string) {
		servers := map[string]map[string]any{owned: {"command": "x"}}
		out, _, err := MergeMCP([]byte(existing), servers, nil)
		if err != nil {
			if must[existing+"\x00"+owned] {
				t.Fatalf("MergeMCP refused a must-succeed seed: %v", err)
			}
			return
		}
		outDoc, err := decodeOne(out)
		if err != nil {
			t.Fatalf("output is not exactly one JSON value: %v\nout=%q", err, out)
		}
		if len(bytes.TrimSpace([]byte(existing))) == 0 {
			return
		}
		inDoc, err := decodeOne([]byte(existing))
		if err != nil {
			t.Fatalf("MergeMCP accepted input that is not exactly one JSON value: %v\nin=%q", err, existing)
		}
		inServers, _ := inDoc["mcpServers"].(map[string]any)
		outServers, _ := outDoc["mcpServers"].(map[string]any)
		for k, v := range inServers {
			if k == owned {
				continue
			}
			got, ok := outServers[k]
			if !ok {
				t.Fatalf("server %q dropped: in=%v\nin=%q\nout=%q", k, v, existing, out)
			}
			if !reflect.DeepEqual(v, got) {
				t.Fatalf("server %q changed: in=%v out=%v\nin=%q\nout=%q", k, v, got, existing, out)
			}
		}
	})
}

// MergeMCP keeps exact numbers, treats null as empty, and refuses trailing data.

func TestMergeMCPKeepsBigInteger(t *testing.T) {
	in := `{"mcpServers":{"u":{"port":9007199254740993}}}`
	out, _, err := MergeMCP([]byte(in), map[string]map[string]any{"o": {"command": "x"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "9007199254740993") {
		t.Fatalf("big integer changed: %s", out)
	}
}

func TestMergeMCPNullAndTrailingData(t *testing.T) {
	servers := map[string]map[string]any{"o": {"command": "x"}}
	// null is treated like an empty file: only the owned server remains.
	out, keys, err := MergeMCP([]byte("null"), servers, nil)
	if err != nil {
		t.Fatalf("null: %v", err)
	}
	if len(keys) != 1 || keys[0] != "o" || !strings.Contains(string(out), `"o"`) {
		t.Fatalf("null: want only the owned server, got keys=%v out=%s", keys, out)
	}
	// Trailing data after the document is refused.
	for _, in := range []string{`{} {"x":1}`, `{"mcpServers":{}} {"keep":"me"}`} {
		if _, _, err := MergeMCP([]byte(in), servers, nil); err == nil {
			t.Fatalf("%q: want an error", in)
		}
	}
}
