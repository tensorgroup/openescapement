// Package esc holds cross-cutting primitives: sentinel errors and hashing.
package esc

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

var (
	ErrManifest     = errors.New("invalid pack manifest")
	ErrFetch        = errors.New("pack fetch failed")
	ErrSignature    = errors.New("signature verification failed")
	ErrLockMismatch = errors.New("lockfile integrity mismatch")
	ErrConstraint   = errors.New("constraint violation")
	ErrConfig       = errors.New("invalid repo config")
	// ErrUsage marks a flag/arity mistake (maps to exit 2, alongside
	// ErrConfig). Used by the `esc pack` command family for a bad flag or
	// wrong argument count.
	ErrUsage = errors.New("usage")
	// ErrOldFormat marks a file in the retired YAML format. It always wraps
	// together with the file's own sentinel, never alone.
	ErrOldFormat = errors.New("old file format")
	// ErrContainment marks a refusal at the filesystem edge: a symlink, a
	// non-regular file, or a path that escapes its directory. It is
	// exit-neutral: exitFor has no case for it, so it stays exit 4.
	ErrContainment = errors.New("containment refusal")
	// ErrServerData marks a bad file in the esc serve data dir (the guidance
	// models.yaml). It matches ErrConfig, so it maps to exit 2, but it says
	// "invalid server data": the file is not repo config.
	ErrServerData error = serverDataError{}
)

type serverDataError struct{}

func (serverDataError) Error() string        { return "invalid server data" }
func (serverDataError) Is(target error) bool { return target == ErrConfig }

type containmentError struct{ msg string }

func (e *containmentError) Error() string        { return e.msg }
func (e *containmentError) Is(target error) bool { return target == ErrContainment }
func (e *containmentError) Unwrap() error        { return nil }

// Containmentf formats a containment refusal. The text is exactly the
// formatted string, with no prefix; the error matches ErrContainment.
func Containmentf(format string, a ...any) error {
	return &containmentError{msg: fmt.Sprintf(format, a...)}
}

type withCause struct{ err, cause error }

func (e *withCause) Error() string   { return e.err.Error() }
func (e *withCause) Unwrap() []error { return []error{e.err, e.cause} }

// WithCause keeps cause in err's chain without changing err's text. A nil
// cause returns err.
func WithCause(err, cause error) error {
	if cause == nil {
		return err
	}
	return &withCause{err: err, cause: cause}
}

// FileError names the esc-owned file an error is about. Error returns the
// wrapped text unchanged.
type FileError struct {
	File string
	Err  error
}

func (e *FileError) Error() string { return e.Err.Error() }
func (e *FileError) Unwrap() error { return e.Err }

// HashBytes returns the canonical hash string for b: "sha256:<hex>".
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}
