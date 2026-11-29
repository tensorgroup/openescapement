package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func gateFixture(t *testing.T, fixture string, allow map[string]bool) []string {
	t.Helper()
	f, err := os.Open("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	blocked, err := gate(f, allow)
	if err != nil {
		t.Fatal(err)
	}
	return blocked
}

func TestGateBlocksReachable(t *testing.T) {
	got := gateFixture(t, "reachable.json", nil)
	if want := []string{"GO-2099-0001"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("blocked %v, want %v", got, want)
	}
}

func TestGateIgnoresUnreachable(t *testing.T) {
	if got := gateFixture(t, "unreachable.json", nil); len(got) != 0 {
		t.Fatalf("blocked %v, want none", got)
	}
}

func TestGateHonorsAllow(t *testing.T) {
	if got := gateFixture(t, "reachable.json", map[string]bool{"GO-2099-0001": true}); len(got) != 0 {
		t.Fatalf("blocked %v, want none", got)
	}
}

func TestGateEmptyTrace(t *testing.T) {
	if got := gateFixture(t, "emptytrace.json", nil); len(got) != 0 {
		t.Fatalf("blocked %v, want none", got)
	}
}

func TestGateRealStream(t *testing.T) {
	got := gateFixture(t, "real.json", nil)
	if want := []string{"GO-2021-0113"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("blocked %v, want %v", got, want)
	}
}

func TestGateBadJSON(t *testing.T) {
	if _, err := gate(strings.NewReader(`{"finding":`), nil); err == nil {
		t.Fatal("want parse error")
	}
}

func TestParseAllow(t *testing.T) {
	in := "# header\n\nGO-2099-0001  2026-12-01  waiting on upstream fix\n"
	got, err := parseAllow(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if !got["GO-2099-0001"] || len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestParseAllowRejectsBadLine(t *testing.T) {
	for _, in := range []string{
		"# c\nGO-2099-0001\n",
		"# c\nGO-2099-0001  2026-12-01\n",
		"# c\nGO-2099-0001  notadate  reason\n",
	} {
		_, err := parseAllow(strings.NewReader(in))
		if err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("input %q: err %v, want one naming line 2", in, err)
		}
	}
}

func TestGateFailsClosedWithoutConfig(t *testing.T) {
	for name, in := range map[string]string{
		"empty":              "",
		"findings no config": `{"finding":{"osv":"GO-2099-0001","trace":[{"function":"Run"}]}}`,
	} {
		if _, err := gate(strings.NewReader(in), nil); err == nil {
			t.Errorf("%s: want error for a stream with no config message", name)
		}
	}
}
