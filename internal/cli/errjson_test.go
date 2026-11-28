package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/engine"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/pack"
	"github.com/tensorgroup/openescapement/internal/source"
)

func wrapOnce(e error) error { return fmt.Errorf("ctx: %w", e) }

func TestKindOf(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want Kind
	}{
		{"usage", esc.ErrUsage, KindUsage},
		{"asUsage", asUsage(errors.New("update: --ref is required")), KindUsage},
		{"config", esc.ErrConfig, KindConfig},
		{"server data", esc.ErrServerData, KindConfig},
		{"manifest", esc.ErrManifest, KindManifest},
		{"constraint", esc.ErrConstraint, KindConstraint},
		{"signature", esc.ErrSignature, KindSignature},
		{"lock-mismatch", esc.ErrLockMismatch, KindLockMismatch},
		{"containmentf", esc.Containmentf("x"), KindContainment},
		{"eloop", &os.PathError{Op: "open", Path: "x", Err: syscall.ELOOP}, KindContainment},
		{"enotdir", &os.PathError{Op: "lstat", Path: "x", Err: syscall.ENOTDIR}, KindContainment},
		{"fetch", esc.ErrFetch, KindFetch},
		{"old config", esc.OldFileError(esc.ErrConfig, "/r/.escapement/config.yaml", "config.json", "fix"), KindOldFormat},
		{"old manifest", esc.OldFileError(esc.ErrManifest, "/p/pack.yaml", "pack.json", "fix"), KindOldFormat},
		{"old server data", esc.OldFileError(esc.ErrServerData, "/d/models.yaml", "models.json", "fix"), KindOldFormat},
		{"plain", errors.New("x"), KindInternal},
		{"not exist", os.ErrNotExist, KindInternal},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := kindOf(wrapOnce(c.err)); got != c.want {
				t.Errorf("kindOf(%v) = %q, want %q", c.err, got, c.want)
			}
		})
	}
}

func TestKindOfRealCauses(t *testing.T) {
	t.Run("fetch local through a regular file", func(t *testing.T) {
		tmp := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmp, "file"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := source.Fetch(context.Background(), config.PackRef{Source: filepath.Join(tmp, "file", "pack")}, t.TempDir(), tmp)
		if got := kindOf(err); got != KindContainment {
			t.Errorf("kind = %q, want containment (%v)", got, err)
		}
	})
	t.Run("fetch local missing", func(t *testing.T) {
		tmp := t.TempDir()
		_, err := source.Fetch(context.Background(), config.PackRef{Source: filepath.Join(tmp, "nope")}, t.TempDir(), tmp)
		if got := kindOf(err); got != KindFetch {
			t.Errorf("kind = %q, want fetch (%v)", got, err)
		}
	})
	t.Run("pack.json symlink loop", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Symlink(pack.ManifestFile, filepath.Join(dir, pack.ManifestFile)); err != nil {
			t.Fatal(err)
		}
		_, err := pack.Load(dir)
		if !errors.Is(err, esc.ErrManifest) {
			t.Fatalf("want ErrManifest in the chain, got %v", err)
		}
		if got := kindOf(err); got != KindContainment {
			t.Errorf("kind = %q, want containment (%v)", got, err)
		}
	})
	t.Run("config.CheckOld with a file at .escapement", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, config.Dir), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := config.CheckOld(root)
		if err == nil {
			t.Fatal("want an error")
		}
		if got := kindOf(err); got != KindContainment {
			t.Errorf("kind = %q, want containment (%v)", got, err)
		}
	})
	t.Run("signature outranks containment", func(t *testing.T) {
		err := fmt.Errorf("%w: %w", esc.ErrSignature, esc.Containmentf("x"))
		if got := kindOf(err); got != KindSignature {
			t.Errorf("kind = %q, want signature", got)
		}
	})
}

// kindSamples gives one error of each kind, keyed by kind.
func kindSamples() map[Kind]error {
	return map[Kind]error{
		KindSignature:    esc.ErrSignature,
		KindLockMismatch: esc.ErrLockMismatch,
		KindContainment:  esc.Containmentf("x"),
		KindOldFormat:    esc.OldFileError(esc.ErrManifest, "/p/pack.yaml", "pack.json", "fix"),
		KindConstraint:   esc.ErrConstraint,
		KindUsage:        asUsage(errors.New("u")),
		KindConfig:       esc.ErrConfig,
		KindManifest:     esc.ErrManifest,
		KindFetch:        esc.ErrFetch,
		KindInternal:     errors.New("plain"),
	}
}

func TestKindPrecedence(t *testing.T) {
	want := []Kind{"signature", "lock-mismatch", "containment", "old-format", "constraint", "usage", "config", "manifest", "fetch", "internal"}
	if !reflect.DeepEqual(allKinds, want) {
		t.Fatalf("allKinds = %v, want %v", allKinds, want)
	}
	samples := kindSamples()
	for i, a := range allKinds {
		if got := kindOf(samples[a]); got != a {
			t.Fatalf("sample for %q classifies as %q", a, got)
		}
		for _, b := range allKinds[i+1:] {
			ea, eb := samples[a], samples[b]
			if got := kindOf(fmt.Errorf("%w: %w", ea, eb)); got != a {
				t.Errorf("join(%s, %s) = %q, want %q", a, b, got, a)
			}
			if got := kindOf(fmt.Errorf("%w: %w", eb, ea)); got != a {
				t.Errorf("join(%s, %s) = %q, want %q", b, a, got, a)
			}
		}
	}
	err := fmt.Errorf("%w: %w", esc.OldFileError(esc.ErrManifest, "/p/pack.yaml", "pack.json", "fix"), esc.ErrSignature)
	if got := kindOf(err); got != KindSignature {
		t.Errorf("old-format + signature = %q, want signature", got)
	}
	if got := exitFor(err); got != 3 {
		t.Errorf("old-format + signature exit = %d, want 3", got)
	}
}

func TestExitForUnchanged(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"signature", esc.ErrSignature, 3},
		{"lock-mismatch", esc.ErrLockMismatch, 3},
		{"constraint", esc.ErrConstraint, 1},
		{"config", esc.ErrConfig, 2},
		{"server data", esc.ErrServerData, 2},
		{"usage", esc.ErrUsage, 2},
		{"manifest", esc.ErrManifest, 4},
		{"fetch", esc.ErrFetch, 4},
		{"containment", esc.Containmentf("x"), 4},
		{"asUsage plain", asUsage(errors.New("x")), 4},
		{"old config", esc.OldFileError(esc.ErrConfig, "/r/config.yaml", "config.json", "fix"), 2},
		{"old manifest", esc.OldFileError(esc.ErrManifest, "/p/pack.yaml", "pack.json", "fix"), 4},
		{"plain", errors.New("x"), 4},
	}
	for _, c := range cases {
		if got := exitFor(wrapOnce(c.err)); got != c.want {
			t.Errorf("%s: exitFor = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestExitCodePrintsAndReturns(t *testing.T) {
	var buf bytes.Buffer
	if got := exitCode(fmt.Errorf("ctx: %w", esc.ErrSignature), &buf); got != 3 {
		t.Errorf("exit = %d, want 3", got)
	}
	if want := "esc: ctx: signature verification failed\n"; buf.String() != want {
		t.Errorf("stderr = %q, want %q", buf.String(), want)
	}
	buf.Reset()
	if got := exitCode(nil, &buf); got != 0 || buf.Len() != 0 {
		t.Errorf("exitCode(nil) = %d, wrote %q", got, buf.String())
	}
}

func TestAsUsage(t *testing.T) {
	if asUsage(nil) != nil {
		t.Error("asUsage(nil) must be nil")
	}
	inner := errors.New("update: --ref is required")
	err := asUsage(inner)
	if err.Error() != inner.Error() {
		t.Errorf("text = %q, want %q", err.Error(), inner.Error())
	}
	if !errors.Is(err, inner) {
		t.Error("asUsage must unwrap to its cause")
	}
}

func encodeString(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func writeCompact(t *testing.T, err error) (raw, compact string) {
	t.Helper()
	var b bytes.Buffer
	if werr := writeErrorObject(&b, newErrorObject(err)); werr != nil {
		t.Fatal(werr)
	}
	var c bytes.Buffer
	if cerr := json.Compact(&c, b.Bytes()); cerr != nil {
		t.Fatalf("compact: %v\n%s", cerr, b.String())
	}
	return b.String(), c.String()
}

func TestErrorObjectShape(t *testing.T) {
	pinErr := func(ref string) error {
		return &engine.PinError{Source: "s", Ref: ref, Err: fmt.Errorf("pack s pinned at v1 has no pack.json; move the pin to a release that has pack.json: %w", esc.OldFileError(esc.ErrManifest, "/c/pack.yaml", "pack.json", "x"))}
	}

	t.Run("pin with ref", func(t *testing.T) {
		err := pinErr("v1")
		_, got := writeCompact(t, err)
		want := `{"error":{"kind":"old-format","exit":4,"detail":` + encodeString(t, err.Error()) + `,"file":"pack.yaml","pack":{"source":"s","ref":"v1"}}}`
		if got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	})
	t.Run("pin without ref has no pack", func(t *testing.T) {
		err := pinErr("")
		_, got := writeCompact(t, err)
		want := `{"error":{"kind":"old-format","exit":4,"detail":` + encodeString(t, err.Error()) + `,"file":"pack.yaml"}}`
		if got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	})
	t.Run("plain error has no file or pack", func(t *testing.T) {
		_, got := writeCompact(t, errors.New("boom"))
		if want := `{"error":{"kind":"internal","exit":4,"detail":"boom"}}`; got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	})
	t.Run("detail round-trips special characters", func(t *testing.T) {
		err := errors.New("a \"q\"\nline <b> & c")
		raw, _ := writeCompact(t, err)
		var o struct {
			Error map[string]any `json:"error"`
		}
		if derr := json.Unmarshal([]byte(raw), &o); derr != nil {
			t.Fatal(derr)
		}
		if o.Error["detail"] != err.Error() {
			t.Errorf("detail = %q, want %q", o.Error["detail"], err.Error())
		}
		if !strings.Contains(raw, "<b> & c") || strings.Contains(raw, `\u003c`) || strings.Contains(raw, `\u0026`) {
			t.Errorf("raw output escapes HTML: %s", raw)
		}
		if _, ok := o.Error["file"]; ok {
			t.Error("unexpected file key")
		}
	})
	t.Run("one final newline", func(t *testing.T) {
		raw, _ := writeCompact(t, errors.New("boom"))
		if !strings.HasSuffix(raw, "}\n") || strings.HasSuffix(raw, "\n\n") {
			t.Errorf("output must end with exactly one newline: %q", raw)
		}
		if !strings.Contains(raw, "\n  \"error\": {") {
			t.Errorf("want two-space indent: %q", raw)
		}
	})
}

func TestUsageObject(t *testing.T) {
	o := usageObject(2, `unknown command "x"`)
	want := errorObject{Error: errorBody{Kind: KindUsage, Exit: 2, Detail: `unknown command "x"`}}
	if !reflect.DeepEqual(o, want) {
		t.Errorf("got %+v, want %+v", o, want)
	}
}

func TestErrorObjectFileIsBaseName(t *testing.T) {
	err := &esc.FileError{File: "/home/u/repo/.escapement/escapement.lock", Err: errors.New("bad lock")}
	if got := newErrorObject(err).Error.File; got != "escapement.lock" {
		t.Fatalf("File = %q, want the base name", got)
	}
}
