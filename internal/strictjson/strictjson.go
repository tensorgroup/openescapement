// Package strictjson reads JSON the way a security control must: a key that
// matches a field only by case folding is refused, a duplicate key is refused
// at every depth, and trailing data is refused. encoding/json alone accepts
// all three, so a "Trust" key could set the field tagged "trust".
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// Options tunes Decode. A case variant of a known field is refused in
// every mode.
type Options struct {
	// AllowUnknown lets keys that match no field pass (the lockfile's mode).
	AllowUnknown bool
}

var (
	unmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
	strictType      = reflect.TypeOf((*Strict)(nil)).Elem()
	rawMessageType  = reflect.TypeOf(json.RawMessage(nil))
)

// Strict marks a type whose UnmarshalJSON checks its own object keys by
// calling Decode. The walker refuses any other type with a custom
// UnmarshalJSON (json.RawMessage excepted), because it cannot see inside.
type Strict interface{ StrictJSON() }

// Decode reads exactly one JSON object from data into v, which must be a
// non-nil pointer. Errors are plain and name a path; callers add a sentinel.
func Decode(data []byte, v any, opt Options) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return errors.New("strictjson: target must be a non-nil pointer")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	tok, err := d.Token()
	if err != nil {
		if err == io.EOF {
			return errors.New("empty input, want a JSON object")
		}
		return err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return errors.New("top-level value must be a JSON object")
	}
	w := walker{opt: opt, dec: d}
	if err := w.object(rv.Type().Elem(), ""); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing data after the top-level value")
	}

	real := json.NewDecoder(bytes.NewReader(data))
	real.UseNumber()
	if !opt.AllowUnknown {
		real.DisallowUnknownFields()
	}
	return real.Decode(v)
}

// Encode renders v with two-space indent, no HTML escaping, and one final
// newline.
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type walker struct {
	opt Options
	dec *json.Decoder
}

func deref(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func custom(t reflect.Type) bool {
	return t.Implements(unmarshalerType) || reflect.PointerTo(t).Implements(unmarshalerType)
}

// resolve dereferences t and decides how to walk it: a nil result means the
// generic walk (custom unmarshaler or no type). A custom unmarshaler without
// the Strict marker is an error.
func resolve(t reflect.Type) (reflect.Type, error) {
	t = deref(t)
	if t == nil || !custom(t) {
		return t, nil
	}
	if t == rawMessageType {
		return nil, nil
	}
	if !t.Implements(strictType) && !reflect.PointerTo(t).Implements(strictType) {
		return nil, fmt.Errorf("type %s has its own UnmarshalJSON but does not implement strictjson.Strict", t)
	}
	return nil, nil
}

// value reads the next value, guided by t (nil means generic walk).
func (w *walker) value(t reflect.Type, path string) error {
	tok, err := w.dec.Token()
	if err != nil {
		return err
	}
	return w.after(tok, t, path)
}

// after handles a value whose first token is already read.
func (w *walker) after(tok json.Token, t reflect.Type, path string) error {
	t, err := resolve(t)
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		return w.object(t, path)
	case '[':
		var elem reflect.Type
		if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
			elem = t.Elem()
		}
		for i := 0; w.dec.More(); i++ {
			if err := w.value(elem, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		_, err := w.dec.Token()
		return err
	}
	return nil
}

type fieldSet map[string]reflect.Type

// fields collects the JSON names of t, flattening untagged embedded structs.
// It fails closed: a name declared twice (encoding/json would pick one by
// dominance) and a self-embedding type are errors.
func fields(t reflect.Type, into fieldSet, stack map[reflect.Type]bool) error {
	if stack[t] {
		return fmt.Errorf("type %s embeds itself", t)
	}
	stack[t] = true
	defer delete(stack, t)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, hasTag := f.Tag.Lookup("json")
		name, _, _ := strings.Cut(tag, ",")
		if tag == "-" {
			continue
		}
		if f.Anonymous && name == "" {
			if ft := deref(f.Type); ft.Kind() == reflect.Struct {
				if err := fields(ft, into, stack); err != nil {
					return err
				}
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if !hasTag || name == "" {
			name = f.Name
		}
		if _, dup := into[name]; dup {
			return fmt.Errorf("type %s declares the JSON name %q more than once", t, name)
		}
		into[name] = f.Type
	}
	return nil
}

// object reads the members of an object whose '{' is already consumed.
func (w *walker) object(t reflect.Type, path string) error {
	t, err := resolve(t)
	if err != nil {
		return err
	}
	var fs fieldSet
	var elem reflect.Type
	if t != nil {
		switch t.Kind() {
		case reflect.Struct:
			fs = fieldSet{}
			if err := fields(t, fs, map[reflect.Type]bool{}); err != nil {
				return err
			}
		case reflect.Map:
			elem = t.Elem()
		}
	}
	seen := map[string]bool{}
	for w.dec.More() {
		kt, err := w.dec.Token()
		if err != nil {
			return err
		}
		key, ok := kt.(string)
		if !ok {
			return fmt.Errorf("%s: object key is not a string", where(path))
		}
		kp := join(path, key)
		if seen[key] {
			return fmt.Errorf("duplicate key %q at %s", key, kp)
		}
		seen[key] = true
		var ft reflect.Type
		if fs != nil {
			ft, ok = fs[key]
			if !ok {
				for name := range fs {
					if strings.EqualFold(name, key) {
						return fmt.Errorf("key %q at %s is a case variant of %q", key, kp, name)
					}
				}
				if !w.opt.AllowUnknown {
					return fmt.Errorf("unknown key %q at %s", key, kp)
				}
			}
		} else {
			ft = elem
		}
		if err := w.value(ft, kp); err != nil {
			return err
		}
	}
	_, err = w.dec.Token()
	return err
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func where(path string) string {
	if path == "" {
		return "top level"
	}
	return path
}
