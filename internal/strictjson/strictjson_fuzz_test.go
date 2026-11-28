package strictjson_test

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/strictjson"
)

// strictDoc has no maps and no any: every object is a struct, with tags
// distinct across structs.
type strictDoc struct {
	Alpha string      `json:"alpha"`
	Sub   strictSub   `json:"sub"`
	List  []strictSub `json:"list"`
	P     *strictSub  `json:"p"`
}

type strictSub struct {
	Beta  string `json:"beta"`
	Gamma int    `json:"gamma"`
}

var seeds = []string{
	`{"trust":"","Trust":"unsigned"}`,
	"{\"truſt\":\"unsigned\"}",
	`{"items":[{"A":"x"}]}`,
	`{"trust":"a","trust":"b"}`,
	`{"servers":{"s":{"k":1,"k":2}}}`,
	`{"nope":1}`,
	`{} {}`, `{}x`, `{}]`, "{}\n", `null`, `[]`, `"x"`, ``,
	`{"servers":{"s":{"port":9007199254740993}}}`,
	`{"servers":{"Trust":{"a":1}}}`,
	`{"skills":[{"path":"p","name":"n"},"q"]}`,
	`{"skills":[{"path":"p","Path":"q"}]}`,
	`{"alpha":"a","Alpha":"b"}`,
	`{"sub":{"beta":"b","gamma":3},"list":[{"beta":"x"}],"p":null}`,
	// Keys that differ from a tag only by a separator.
	`{"a_lpha":"x"}`, `{"a-lpha":"x"}`, `{"sub":{"b_eta":"x","g-amma":1}}`,
}

var mustSucceed = []string{
	`{"trust":"t","nested":{"k":"v"},"items":[{"a":"x"}],"ptr":{"k":"p"},"servers":{"s":{"port":9007199254740993,"args":["a",{"b":null}]}},"skills":[{"path":"p","name":"n"},"q"],"extra":{"z":[1,2]}}` + "\n",
}

// dupWalk reports whether any object in data repeats a key.
func dupWalk(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var walk func() bool
	walk = func() bool {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		switch tok {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, _ := d.Token()
				ks, _ := k.(string)
				if seen[ks] {
					return true
				}
				seen[ks] = true
				if walk() {
					return true
				}
			}
			d.Token()
		case json.Delim('['):
			for d.More() {
				if walk() {
					return true
				}
			}
			d.Token()
		}
		return false
	}
	return walk()
}

// keys collects every object key in data.
func keys(data []byte) []string {
	d := json.NewDecoder(bytes.NewReader(data))
	var out []string
	var walk func()
	walk = func() {
		tok, err := d.Token()
		if err != nil {
			return
		}
		switch tok {
		case json.Delim('{'):
			for d.More() {
				k, _ := d.Token()
				ks, _ := k.(string)
				out = append(out, ks)
				walk()
			}
			d.Token()
		case json.Delim('['):
			for d.More() {
				walk()
			}
			d.Token()
		}
	}
	walk()
	return out
}

func FuzzDecode(f *testing.F) {
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	for _, s := range mustSucceed {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, allow := range []bool{false, true} {
			opt := strictjson.Options{AllowUnknown: allow}
			var v doc
			if err := strictjson.Decode(data, &v, opt); err != nil {
				continue
			}
			// plain decoder also accepts, and agrees
			var plain doc
			pd := json.NewDecoder(bytes.NewReader(data))
			pd.UseNumber()
			if !allow {
				pd.DisallowUnknownFields()
			}
			if err := pd.Decode(&plain); err != nil {
				t.Fatalf("strict accepted, plain refused: %v\n%q", err, data)
			}
			if _, err := pd.Token(); err != io.EOF {
				t.Fatalf("strict accepted trailing data: %q", data)
			}
			if !reflect.DeepEqual(v, plain) {
				t.Fatalf("values differ: %#v vs %#v", v, plain)
			}
			// round trip
			out, err := strictjson.Encode(v)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			var back doc
			if err := strictjson.Decode(out, &back, opt); err != nil {
				t.Fatalf("re-decode: %v\n%s", err, out)
			}
			if !reflect.DeepEqual(v, back) {
				t.Fatalf("round trip differs: %#v vs %#v", v, back)
			}
			if dupWalk(data) {
				t.Fatalf("strict accepted a duplicate key: %q", data)
			}
		}
		// struct-only type, strict mode: every key is a tag, byte for byte
		var sd strictDoc
		if err := strictjson.Decode(data, &sd, strictjson.Options{}); err == nil {
			tags := map[string]bool{"alpha": true, "sub": true, "list": true, "p": true, "beta": true, "gamma": true}
			for _, k := range keys(data) {
				if !tags[k] {
					for tag := range tags {
						if strings.EqualFold(tag, k) {
							t.Fatalf("case variant %q accepted: %q", k, data)
						}
					}
					t.Fatalf("unknown key %q accepted: %q", k, data)
				}
			}
		}
	})
}

// filterKnown drops every key not byte-equal to a tag, recursively, from a
// document of strictDoc's shape.
func filterKnown(v any, tags map[string]bool) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if tags[k] {
				out[k] = filterKnown(e, tags)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = filterKnown(e, tags)
		}
		return out
	}
	return v
}

// FuzzDecodeAllowUnknown: with AllowUnknown, the strict result equals a plain
// decode of the input with every non-tag key removed.
func FuzzDecodeAllowUnknown(f *testing.F) {
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Add([]byte(`{"x":{"y":1},"alpha":"a","sub":{"beta":"b","zzz":[1]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		var got strictDoc
		if err := strictjson.Decode(data, &got, strictjson.Options{AllowUnknown: true}); err != nil {
			return
		}
		var generic any
		gd := json.NewDecoder(bytes.NewReader(data))
		gd.UseNumber()
		if err := gd.Decode(&generic); err != nil {
			t.Fatalf("strict accepted, plain refused: %v", err)
		}
		tags := map[string]bool{"alpha": true, "sub": true, "list": true, "p": true, "beta": true, "gamma": true}
		filtered, _ := json.Marshal(filterKnown(generic, tags))
		var want strictDoc
		wd := json.NewDecoder(bytes.NewReader(filtered))
		wd.UseNumber()
		if err := wd.Decode(&want); err != nil {
			t.Fatalf("filtered input refused: %v\n%s", err, filtered)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("differs from filtered decode: %#v vs %#v\ninput %q", got, want, data)
		}
	})
}

func TestFuzzSeedsMustSucceed(t *testing.T) {
	for _, s := range mustSucceed {
		for _, allow := range []bool{false, true} {
			var v doc
			if err := strictjson.Decode([]byte(s), &v, strictjson.Options{AllowUnknown: allow}); err != nil {
				t.Fatalf("%q: %v", s, err)
			}
		}
	}
}
