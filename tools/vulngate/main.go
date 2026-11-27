// Command vulngate fails the build on a reachable govulncheck finding that is
// not listed in govulncheck.allow at the repo root.
//
// Usage: go -C tools run ./vulngate <repo-root>
// Exit 0: clean. Exit 1: a reachable finding not in the allow file.
// Exit 2: usage, parse, or tool error.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type message struct {
	Config *json.RawMessage `json:"config"`
	OSV    *struct {
		ID      string `json:"id"`
		Summary string `json:"summary"`
	} `json:"osv"`
	Finding *struct {
		OSV   string `json:"osv"`
		Trace []struct {
			Function string `json:"function"`
		} `json:"trace"`
	} `json:"finding"`
}

// scan reads a govulncheck -format json stream. It returns the sorted IDs of
// reachable findings (first trace frame names a function) that are not
// allowed, and the OSV summaries seen in the stream.
func scan(stream io.Reader, allow map[string]bool) ([]string, map[string]string, error) {
	dec := json.NewDecoder(stream)
	seen := map[string]bool{}
	sawConfig := false
	summaries := map[string]string{}
	for {
		var m message
		if err := dec.Decode(&m); err == io.EOF {
			break
		} else if err != nil {
			return nil, nil, fmt.Errorf("parse govulncheck stream: %w", err)
		}
		if m.Config != nil {
			sawConfig = true
		}
		if m.OSV != nil {
			summaries[m.OSV.ID] = m.OSV.Summary
		}
		f := m.Finding
		if f == nil || len(f.Trace) == 0 || f.Trace[0].Function == "" {
			continue
		}
		if !allow[f.OSV] {
			seen[f.OSV] = true
		}
	}
	if !sawConfig {
		return nil, nil, errors.New("govulncheck stream has no config message (empty or truncated scan)")
	}
	blocked := make([]string, 0, len(seen))
	for id := range seen {
		blocked = append(blocked, id)
	}
	sort.Strings(blocked)
	return blocked, summaries, nil
}

func gate(stream io.Reader, allow map[string]bool) (blocked []string, err error) {
	blocked, _, err = scan(stream, allow)
	return blocked, err
}

// parseAllow reads lines of "ID  YYYY-MM-DD  reason". Blank lines and lines
// starting with # are skipped.
func parseAllow(r io.Reader) (map[string]bool, error) {
	allow := map[string]bool{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return nil, fmt.Errorf("govulncheck.allow line %d: want \"ID  YYYY-MM-DD  reason\", got %q", n, line)
		}
		if _, err := time.Parse("2006-01-02", fields[1]); err != nil {
			return nil, fmt.Errorf("govulncheck.allow line %d: bad date %q", n, fields[1])
		}
		allow[fields[0]] = true
	}
	return allow, sc.Err()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: vulngate <repo-root>")
		return 2
	}
	root, err := filepath.Abs(args[0])
	if err != nil {
		fmt.Fprintln(stderr, "vulngate:", err)
		return 2
	}
	allow, err := loadAllow(filepath.Join(root, "govulncheck.allow"))
	if err != nil {
		fmt.Fprintln(stderr, "vulngate:", err)
		return 2
	}
	out, err := runGovulncheck(root, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "vulngate:", err)
		return 2
	}
	blocked, summaries, err := scan(strings.NewReader(out), allow)
	if err != nil {
		fmt.Fprintln(stderr, "vulngate:", err)
		return 2
	}
	for _, id := range blocked {
		fmt.Fprintf(stdout, "%s  %s\n", id, summaries[id])
	}
	if len(blocked) > 0 {
		fmt.Fprintf(stderr, "vulngate: %d reachable finding(s) not in govulncheck.allow\n", len(blocked))
		return 1
	}
	fmt.Fprintln(stdout, "vulngate: no reachable findings")
	return 0
}

func loadAllow(path string) (map[string]bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseAllow(f)
}

// runGovulncheck builds the pinned govulncheck from the tools module (the
// working directory) and scans the repo. In JSON mode govulncheck exits 0 even
// with findings, so any non-zero exit is a tool error.
func runGovulncheck(root string, stderr io.Writer) (string, error) {
	tmp, err := os.MkdirTemp("", "vulngate")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "govulncheck")
	build := exec.Command("go", "build", "-o", bin, "golang.org/x/vuln/cmd/govulncheck")
	build.Stderr = stderr
	if err := build.Run(); err != nil {
		return "", fmt.Errorf("build govulncheck: %w", err)
	}
	scan := exec.Command(bin, "-C", root, "-format", "json", "./...")
	scan.Stderr = stderr
	b, err := scan.Output()
	if err != nil {
		return "", fmt.Errorf("govulncheck: %w", err)
	}
	return string(b), nil
}
