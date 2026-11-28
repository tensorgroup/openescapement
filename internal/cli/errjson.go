package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"syscall"

	"github.com/tensorgroup/openescapement/internal/engine"
	"github.com/tensorgroup/openescapement/internal/esc"
)

// Kind names the class of a failure in the --json error object. Agents
// branch on it, so the strings are a stable contract.
type Kind string

const (
	KindUsage        Kind = "usage"
	KindConfig       Kind = "config"
	KindManifest     Kind = "manifest"
	KindConstraint   Kind = "constraint"
	KindSignature    Kind = "signature"
	KindLockMismatch Kind = "lock-mismatch"
	KindContainment  Kind = "containment"
	KindFetch        Kind = "fetch"
	KindOldFormat    Kind = "old-format"
	KindInternal     Kind = "internal"
)

// allKinds is every kind in precedence order: kindOf returns the first that
// matches. The exit-3 kinds and containment come first, because they are the
// strongest stop.
var allKinds = []Kind{
	KindSignature,
	KindLockMismatch,
	KindContainment,
	KindOldFormat,
	KindConstraint,
	KindUsage,
	KindConfig,
	KindManifest,
	KindFetch,
	KindInternal,
}

// kindOf classifies a non-nil error. It is total: an error that matches no
// sentinel is KindInternal.
func kindOf(err error) Kind {
	for _, k := range allKinds {
		if kindMatches(err, k) {
			return k
		}
	}
	return KindInternal
}

func kindMatches(err error, k Kind) bool {
	switch k {
	case KindSignature:
		return errors.Is(err, esc.ErrSignature)
	case KindLockMismatch:
		return errors.Is(err, esc.ErrLockMismatch)
	case KindContainment:
		return errors.Is(err, esc.ErrContainment) || errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR)
	case KindOldFormat:
		return errors.Is(err, esc.ErrOldFormat)
	case KindConstraint:
		return errors.Is(err, esc.ErrConstraint)
	case KindUsage:
		var u *usageError
		return errors.Is(err, esc.ErrUsage) || errors.As(err, &u)
	case KindConfig:
		return errors.Is(err, esc.ErrConfig)
	case KindManifest:
		return errors.Is(err, esc.ErrManifest)
	case KindFetch:
		return errors.Is(err, esc.ErrFetch)
	default:
		return true
	}
}

// exitFor maps an error to its process exit code. The kind does not change
// the exit: a usageError and a containment refusal both stay exit 4.
func exitFor(err error) int {
	switch {
	case errors.Is(err, esc.ErrSignature), errors.Is(err, esc.ErrLockMismatch):
		return 3
	case errors.Is(err, esc.ErrConstraint):
		return 1
	case errors.Is(err, esc.ErrConfig), errors.Is(err, esc.ErrUsage):
		return 2
	default:
		return 4
	}
}

// usageError marks a usage mistake that keeps exit 4 (update without --ref,
// update source selection, init over an existing config). It changes
// neither the text nor the exit, only the kind.
type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

// asUsage marks err as kind usage. nil stays nil.
func asUsage(err error) error {
	if err == nil {
		return nil
	}
	return &usageError{err: err}
}

// errorObject is the one JSON object a failing --json command writes.
type errorObject struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Kind   Kind       `json:"kind"`
	Exit   int        `json:"exit"`
	Detail string     `json:"detail"`
	File   string     `json:"file,omitempty"`
	Pack   *errorPack `json:"pack,omitempty"`
}

type errorPack struct {
	Source string `json:"source"`
	Ref    string `json:"ref"`
}

// newErrorObject builds the object for a non-nil err. detail is the text
// human mode prints after "esc: ". file comes from an *esc.FileError, and
// pack from an *engine.PinError that has a ref.
func newErrorObject(err error) errorObject {
	b := errorBody{Kind: kindOf(err), Exit: exitFor(err), Detail: err.Error()}
	var fe *esc.FileError
	if errors.As(err, &fe) {
		b.File = filepath.Base(fe.File)
	}
	var pe *engine.PinError
	if errors.As(err, &pe) && pe.Ref != "" {
		b.Pack = &errorPack{Source: pe.Source, Ref: pe.Ref}
	}
	return errorObject{Error: b}
}

// usageObject builds a usage object for a failure that has no error value
// (an unknown command, a flag parse failure).
func usageObject(exit int, detail string) errorObject {
	return errorObject{Error: errorBody{Kind: KindUsage, Exit: exit, Detail: detail}}
}

// writeErrorObject writes o with two-space indent, no HTML escaping, and one
// final newline, like the status report.
func writeErrorObject(w io.Writer, o errorObject) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(o); err != nil {
		return fmt.Errorf("writing error object: %w", err)
	}
	return nil
}
