package updatecheck

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
)

const (
	logFileName = "update-log.jsonl"
	maxEntries  = 50

	// outboxFileName names the telemetry outbox (internal/publisher). Kept
	// as its own unexported copy here rather than importing the publisher
	// package for one constant; ensureGitignore lists it so whichever of
	// the update-log or the outbox writes first converges .gitignore on
	// both, without publisher reaching into this package's unexported
	// internals.
	outboxFileName = "outbox.jsonl"
)

// Entry is one line of .escapement/update-log.jsonl.
type Entry struct {
	Time    time.Time    `json:"time"`
	Outcome Outcome      `json:"outcome"`
	Cadence string       `json:"cadence,omitempty"`
	Packs   []PackStatus `json:"packs,omitempty"`
	Prompt  string       `json:"prompt"` // none | accepted | declined
}

func logPath(root string) string {
	return filepath.Join(root, config.Dir, logFileName)
}

// LoadLog reads the JSONL log; returns (nil, nil) if the file does not exist.
// A symlinked log file is refused with a plain error.
// Lines that fail to parse (a truncated tail or a hand-edited line) are
// silently skipped so one corrupt line never makes the whole history
// unreadable. Errors are returned only for real I/O failures.
func LoadLog(root string) ([]Entry, error) {
	data, err := esc.ReadFileNoFollow(logPath(root))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var e Entry
		if err := json.Unmarshal(line, &e); err != nil {
			continue // corrupt line: drop the entry, keep the rest
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// LastEntry returns the newest entry, or nil.
func LastEntry(es []Entry) *Entry {
	if len(es) == 0 {
		return nil
	}
	return &es[len(es)-1]
}

// LastSuccess returns the newest ok_current/ok_updates entry, or nil.
func LastSuccess(es []Entry) *Entry {
	for i := len(es) - 1; i >= 0; i-- {
		if es[i].Outcome == OutcomeOKCurrent || es[i].Outcome == OutcomeOKUpdates {
			return &es[i]
		}
	}
	return nil
}

// appendLog appends e, trims to the last maxEntries, and rewrites the file
// atomically. It also ensures the gitignore entry so the per-clone log is
// never committed regardless of when the repo was initialized. A symlinked
// .escapement dir (config.EnsureDir) or a symlinked log file
// (esc.WriteFileAtomic) is refused with a plain error before any write.
func appendLog(root string, e Entry) error {
	if err := config.EnsureDir(root); err != nil {
		return err
	}
	ensureGitignore(root)
	entries, _ := LoadLog(root)
	entries = append(entries, e)
	if len(entries) > maxEntries {
		entries = entries[len(entries)-maxEntries:]
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, en := range entries {
		if err := enc.Encode(en); err != nil {
			return err
		}
	}
	return esc.WriteFileAtomic(logPath(root), buf.Bytes(), 0o644)
}

// gitignoreEntries lists every per-clone file ensureGitignore keeps out of
// git. The update log and the telemetry outbox are both named here so
// whichever one's writer runs first leaves .gitignore complete, in one
// place, rather than each writer maintaining its own partial list.
var gitignoreEntries = []string{logFileName, outboxFileName}

// GitignoreBody is the content of a new .escapement/.gitignore: one line
// per entry of gitignoreEntries. esc init scaffolds it, so the one list
// stays in this package.
func GitignoreBody() string {
	return strings.Join(gitignoreEntries, "\n") + "\n"
}

// EnsureGitignore is ensureGitignore for the other writers of a per-clone
// file: the telemetry outbox (internal/publisher) calls it before each write.
func EnsureGitignore(root string) { ensureGitignore(root) }

// ensureGitignore makes .escapement/.gitignore ignore the update log and
// the telemetry outbox. It is best-effort: a failure here must never fail
// the invoking command. It never writes through a symlink: a symlinked
// .escapement dir or .gitignore is left alone.
func ensureGitignore(root string) {
	if config.EnsureDir(root) != nil {
		return
	}
	p := filepath.Join(root, config.Dir, ".gitignore")
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		return
	}
	data, err := os.ReadFile(p)
	if err == nil {
		present := map[string]bool{}
		for _, line := range strings.Split(string(data), "\n") {
			present[strings.TrimSpace(line)] = true
		}
		var missing []string
		for _, name := range gitignoreEntries {
			if !present[name] {
				missing = append(missing, name)
			}
		}
		if len(missing) == 0 {
			return
		}
		f, err := esc.OpenAppend(p)
		if err != nil {
			return
		}
		defer f.Close()
		if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
			f.WriteString("\n")
		}
		for _, name := range missing {
			f.WriteString(name + "\n")
		}
		return
	}
	if !os.IsNotExist(err) {
		return // real read error: don't clobber an existing .gitignore
	}
	_ = esc.CreateNew(p, []byte(GitignoreBody()), 0o644)
}
