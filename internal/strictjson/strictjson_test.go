package strictjson_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/strictjson"
)

// union has its own UnmarshalJSON on the pointer receiver and no tags.
type union struct {
	Path string
	Name string
}

func (u *union) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		u.Path = s
		return nil
	}
	var o struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := strictjson.Decode(b, &o, strictjson.Options{}); err != nil {
		return err
	}
	u.Path, u.Name = o.Path, o.Name
	return nil
}

func (union) StrictJSON() {}

func (u union) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"path": u.Path, "name": u.Name})
}

type inner struct {
	K string `json:"k"`
}

type item struct {
	A string `json:"a"`
}

type doc struct {
	Trust   string                    `json:"trust"`
	Nested  inner                     `json:"nested"`
	Items   []item                    `json:"items"`
	Ptr     *inner                    `json:"ptr"`
	Servers map[string]map[string]any `json:"servers"`
	Skills  []union                   `json:"skills"`
	Extra   any                       `json:"extra"`
}

func dec(in string, opt strictjson.Options) (doc, error) {
	var d doc
	err := strictjson.Decode([]byte(in), &d, opt)
	return d, err
}

func TestDecodeRefusesCaseVariant(t *testing.T) {
	cases := []struct{ in, key string }{
		{`{"trust":"","Trust":"unsigned"}`, "Trust"},
		{"{\"truſt\":\"unsigned\"}", "truſt"},
		{`{"items":[{"A":"x"}]}`, `"A"`},
		{`{"nested":{"K":"x"}}`, `"K"`},
		{`{"ptr":{"K":"x"}}`, `"K"`},
	}
	for _, c := range cases {
		for _, allow := range []bool{false, true} {
			_, err := dec(c.in, strictjson.Options{AllowUnknown: allow})
			if err == nil {
				t.Fatalf("%q allow=%v: expected error", c.in, allow)
			}
			if !strings.Contains(err.Error(), c.key) {
				t.Fatalf("%q: error %q does not name key %s", c.in, err, c.key)
			}
		}
	}
}

func TestDecodeRefusesDuplicate(t *testing.T) {
	for _, in := range []string{
		`{"trust":"a","tru\u0073t":"b"}`,
		`{"items":[{"a":"x","a":"y"}]}`,
		`{"servers":{"s":{"k":1,"k":2}}}`,
		`{"servers":{"s":{},"s":{}}}`,
		`{"trust":"a","trust":"b"}`,
		`{"extra":{"x":1,"x":2}}`,
		`{"nested":{"k":"a","k":"b"}}`,
		`{"skills":[{"path":"p","path":"q"}]}`,
	} {
		for _, allow := range []bool{false, true} {
			if _, err := dec(in, strictjson.Options{AllowUnknown: allow}); err == nil {
				t.Fatalf("%q allow=%v: expected error", in, allow)
			}
		}
	}
}

func TestDecodeRefusesUnknown(t *testing.T) {
	if _, err := dec(`{"nope":1}`, strictjson.Options{}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := dec(`{"nested":{"nope":1}}`, strictjson.Options{}); err == nil {
		t.Fatal("expected error at depth")
	}
	d, err := dec(`{"nope":{"x":[1]},"trust":"t"}`, strictjson.Options{AllowUnknown: true})
	if err != nil || d.Trust != "t" {
		t.Fatalf("got %+v, %v", d, err)
	}
	// duplicates inside an allowed unknown key are still refused
	if _, err := dec(`{"nope":{"x":1,"x":2}}`, strictjson.Options{AllowUnknown: true}); err == nil {
		t.Fatal("expected duplicate error")
	}
}

func TestDecodeRefusesTrailingData(t *testing.T) {
	for _, in := range []string{`{} {}`, `{}x`, `{}]`} {
		if _, err := dec(in, strictjson.Options{}); err == nil {
			t.Fatalf("%q: expected error", in)
		}
	}
	for _, in := range []string{"{}\n", "{}  "} {
		if _, err := dec(in, strictjson.Options{}); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
	}
}

func TestDecodeRefusesNonObjectTop(t *testing.T) {
	for _, in := range []string{`null`, `[]`, `"x"`, ``, `1`} {
		if _, err := dec(in, strictjson.Options{}); err == nil {
			t.Fatalf("%q: expected error", in)
		}
	}
}

func TestDecodeKeepsBigIntegers(t *testing.T) {
	d, err := dec(`{"servers":{"s":{"port":9007199254740993}}}`, strictjson.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := d.Servers["s"]["port"]
	if n, ok := got.(json.Number); !ok || n != json.Number("9007199254740993") {
		t.Fatalf("got %#v", got)
	}
}

func TestDecodeMapKeysAreFree(t *testing.T) {
	d, err := dec(`{"servers":{"Trust":{"a":1},"trust":{}}}`, strictjson.Options{})
	if err != nil || len(d.Servers) != 2 {
		t.Fatalf("got %+v, %v", d, err)
	}
}

func TestDecodeUnionPointerReceiver(t *testing.T) {
	d, err := dec(`{"skills":[{"path":"p","name":"n"},"q"]}`, strictjson.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Skills[0] != (union{"p", "n"}) || d.Skills[1].Path != "q" {
		t.Fatalf("got %+v", d.Skills)
	}
}

func TestDecodeUnionChecksOwnKeys(t *testing.T) {
	for _, in := range []string{
		`{"skills":[{"path":"p","Path":"q"}]}`,
		`{"skills":[{"path":"p","nmae":"x"}]}`,
	} {
		for _, allow := range []bool{false, true} {
			if _, err := dec(in, strictjson.Options{AllowUnknown: allow}); err == nil {
				t.Fatalf("%q allow=%v: expected error", in, allow)
			}
		}
	}
}

func TestEncodeFormat(t *testing.T) {
	out, err := strictjson.Encode(struct {
		S string `json:"s"`
		N int    `json:"n"`
	}{"<&>", 1})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"s\": \"<&>\",\n  \"n\": 1\n}\n"
	if string(out) != want {
		t.Fatalf("got %q want %q", out, want)
	}
	if bytes.HasSuffix(out, []byte("\n\n")) {
		t.Fatal("more than one final newline")
	}
}

// Dominance: encoding/json lets the shallower field win, so a shadowed
// field would let a case variant through. The reader fails closed instead.
type shEmb struct {
	X map[string]any `json:"x"`
}
type shIn struct {
	K string `json:"k"`
}
type shOuter struct {
	X shIn `json:"x"`
	shEmb
}

type selfEmb struct {
	*selfEmb
	A string `json:"a"`
}

func TestDecodeRefusesShadowedField(t *testing.T) {
	var o shOuter
	err := strictjson.Decode([]byte(`{"x":{"K":"set"}}`), &o, strictjson.Options{})
	if err == nil || !strings.Contains(err.Error(), `"x"`) {
		t.Fatalf("want an error naming x, got %v", err)
	}
}

func TestDecodeRefusesSelfEmbedding(t *testing.T) {
	var s selfEmb
	if err := strictjson.Decode([]byte(`{"a":"x"}`), &s, strictjson.Options{}); err == nil {
		t.Fatal("expected error, not a recursion")
	}
}

type loose struct{ V string }

func (l *loose) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &l.V) }

type marked struct{ V string }

func (*marked) StrictJSON() {}
func (m *marked) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &m.V)
}

func TestDecodeRefusesCustomWithoutMarker(t *testing.T) {
	var a struct {
		L loose `json:"l"`
	}
	err := strictjson.Decode([]byte(`{"l":"x"}`), &a, strictjson.Options{})
	if err == nil || !strings.Contains(err.Error(), "loose") {
		t.Fatalf("want an error naming loose, got %v", err)
	}
	var b struct {
		M []marked `json:"m"`
	}
	if err := strictjson.Decode([]byte(`{"m":["x"]}`), &b, strictjson.Options{}); err != nil || b.M[0].V != "x" {
		t.Fatalf("marked type: %+v %v", b, err)
	}
	var c struct {
		R json.RawMessage `json:"r"`
	}
	if err := strictjson.Decode([]byte(`{"r":{"z":1}}`), &c, strictjson.Options{}); err != nil {
		t.Fatalf("RawMessage: %v", err)
	}
}

// sepDoc has tags that a separator-blind matcher would confuse with keys
// that only add or drop `-` or `_`.
type sepDoc struct {
	Alpha   string   `json:"alpha"`
	Files   []string `json:"files"`
	Signers string   `json:"allowed_signers_file"`
}

// TestDecodeSeparatorVariantDoesNotSetField: in AllowUnknown mode a key that
// differs from a tag only by `-` or `_` is an unknown key. It must not set
// the field, so a JSON matcher that ignores separators (encoding/json v2's
// case-insensitive mode does) cannot slip a value in. Strict mode refuses it.
func TestDecodeSeparatorVariantDoesNotSetField(t *testing.T) {
	cases := []string{
		`{"a_lpha":"x"}`,
		`{"a-lpha":"x"}`,
		`{"alpha_":"x"}`,
		`{"_alpha":"x"}`,
		`{"f_i_l_e_s":["x"]}`,
		`{"fi-les":["x"]}`,
		`{"allowedsignersfile":"x"}`,
		`{"allowed-signers-file":"x"}`,
		`{"allowed_signers-file":"x"}`,
		`{"allowed__signers_file":"x"}`,
	}
	for _, in := range cases {
		var d sepDoc
		if err := strictjson.Decode([]byte(in), &d, strictjson.Options{AllowUnknown: true}); err == nil {
			if d.Alpha != "" || d.Files != nil || d.Signers != "" {
				t.Errorf("AllowUnknown: %s set a field: %+v", in, d)
			}
		}
		if err := strictjson.Decode([]byte(in), &sepDoc{}, strictjson.Options{}); err == nil {
			t.Errorf("strict: %s accepted", in)
		}
	}
}
