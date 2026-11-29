package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
)

// builtinHash is the lock hash of a built-in pack whose SKILL.md is body.
func builtinHash(t *testing.T, body string) string {
	t.Helper()
	h, err := pack.DirHashFS(builtinMapFS(body), ".")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// setBuiltinLock rewrites the lock's builtin:esc pack record.
func setBuiltinLock(t *testing.T, root string, mut func(*lockfile.LockPack)) {
	t.Helper()
	lock := mustLock(t, root)
	lp := lock.Pack(config.BuiltinSource, "")
	if lp == nil {
		t.Fatal("no built-in lock pack")
	}
	mut(lp)
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
}

func applyErr(t *testing.T, root string, cfg *config.Config, force bool) error {
	t.Helper()
	plan, err := PlanConfig(context.Background(), root, cfg)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	_, err = Apply(root, plan, force)
	return err
}

func versionFinding(st *StatusResult) *Finding {
	for i := range st.Findings {
		if st.Findings[i].Kind == KindBuiltinVersion {
			return &st.Findings[i]
		}
	}
	return nil
}

func assertSkills(t *testing.T, root, body string) {
	t.Helper()
	for _, n := range builtinSkillNames {
		if got := readRel(t, root, ".claude/skills/"+n+"/SKILL.md"); got != body {
			t.Errorf("%s/SKILL.md = %q, want %q", n, got, body)
		}
	}
}

func assertRefuses(t *testing.T, err error, locked string) {
	t.Helper()
	if !errors.Is(err, esc.ErrConstraint) {
		t.Fatalf("apply err = %v, want a constraint refusal", err)
	}
	if err.Error() != behindDetail(locked) {
		t.Errorf("apply err = %q, want %q", err.Error(), behindDetail(locked))
	}
}

func TestBuiltinOlderRefuses(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	cfg := builtinCfg("skills")
	withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
	planApply(t, root, cfg, false)
	tree, lockBytes := readTree(t, root), readLockBytes(t, root)

	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	st := statusOf(t, root, cfg)
	var vf []Finding
	for _, f := range st.Findings {
		if f.Kind == KindBuiltinVersion {
			vf = append(vf, f)
		}
		if strings.HasPrefix(f.Subject, ".claude/skills/esc-") {
			t.Errorf("finding for a built-in skill: %+v", f)
		}
	}
	want := Finding{Subject: "builtin:esc", Kind: KindBuiltinVersion, State: VersionBehind, Local: LocalNone, Detail: behindDetail("1.1.0")}
	if len(vf) != 1 || !reflect.DeepEqual(vf[0], want) {
		t.Errorf("version findings = %+v, want [%+v]", vf, want)
	}
	if st.Clean() {
		t.Error("status is clean on an older esc")
	}

	assertRefuses(t, applyErr(t, root, cfg, false), "1.1.0")
	if got := readTree(t, root); !reflect.DeepEqual(got, tree) {
		t.Errorf("tree changed on a refused sync")
	}
	if got := readLockBytes(t, root); !bytes.Equal(got, lockBytes) {
		t.Errorf("lockfile changed on a refused sync")
	}

	planApply(t, root, cfg, true)
	assertSkills(t, root, "v1\n")
	if lp := mustLock(t, root).Pack(config.BuiltinSource, ""); lp == nil || lp.EscVersion != "1.0.0" {
		t.Errorf("lock pack = %+v, want esc_version 1.0.0", lp)
	}
	if st := statusOf(t, root, cfg); !st.Clean() {
		t.Errorf("status after force is not clean: %+v", st.Findings)
	}
}

func TestBuiltinRefusalUsesRunningVersion(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	cfg := builtinCfg("skills")

	t.Run("lock caught up after the plan", func(t *testing.T) {
		root := t.TempDir()
		withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
		planApply(t, root, cfg, false)
		withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
		plan, err := PlanConfig(context.Background(), root, cfg)
		if err != nil {
			t.Fatal(err)
		}
		setBuiltinLock(t, root, func(lp *lockfile.LockPack) {
			lp.EscVersion, lp.Hash = "1.0.0", builtinHash(t, "v1\n")
		})
		if _, err := Apply(root, plan, false); err != nil {
			t.Errorf("apply err = %v, want success on the reloaded lock", err)
		}
	})

	t.Run("lock moved ahead after the plan", func(t *testing.T) {
		root := t.TempDir()
		withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
		planApply(t, root, cfg, false)
		plan, err := PlanConfig(context.Background(), root, cfg)
		if err != nil {
			t.Fatal(err)
		}
		setBuiltinLock(t, root, func(lp *lockfile.LockPack) {
			lp.EscVersion, lp.Hash = "1.1.0", builtinHash(t, "v2\n")
		})
		_, err = Apply(root, plan, false)
		assertRefuses(t, err, "1.1.0")
	})
}

func TestBuiltinContainmentBeatsVersion(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	cfg := builtinCfg("skills")
	setup := func() string {
		root := t.TempDir()
		withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
		planApply(t, root, cfg, false)
		withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
		return root
	}

	root := setup()
	p := filepath.Join(root, ".claude/skills/esc-setup/SKILL.md")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "elsewhere"), p); err != nil {
		t.Fatal(err)
	}
	err := applyErr(t, root, cfg, false)
	if !errors.Is(err, esc.ErrContainment) || errors.Is(err, esc.ErrConstraint) {
		t.Errorf("err = %v, want containment and not constraint", err)
	}

	assertRefuses(t, applyErr(t, setup(), cfg, false), "1.1.0")
}

func TestBuiltinSkippedUpgradeKeepsLockPack(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	cfg := builtinCfg("skills")
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	planApply(t, root, cfg, false)
	h1 := builtinHash(t, "v1\n")
	writeUnder(t, root, ".claude/skills/esc-setup/SKILL.md", "our edit\n")

	withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
	_, res := planApply(t, root, cfg, false)
	if s := skipFor(res, ".claude/skills/esc-setup"); s == nil || s.Cause != SkipHandEdited {
		t.Errorf("skipped = %+v, want esc-setup hand-edited", res.Skipped)
	}
	for _, n := range []string{"esc-configure", "esc-maintain"} {
		if got := readRel(t, root, ".claude/skills/"+n+"/SKILL.md"); got != "v2\n" {
			t.Errorf("%s = %q, want v2", n, got)
		}
	}
	lp := mustLock(t, root).Pack(config.BuiltinSource, "")
	if lp == nil || lp.Hash != h1 || lp.EscVersion != "1.0.0" {
		t.Errorf("lock pack = %+v, want {hash %s, esc_version 1.0.0}", lp, h1)
	}

	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	if err := applyErr(t, root, cfg, false); err != nil {
		t.Errorf("apply err = %v, want no refusal (same hash as the lock pack)", err)
	}
}

func TestBuiltinNewerUpdates(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	cfg := builtinCfg("skills")
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	planApply(t, root, cfg, false)

	withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
	st := statusOf(t, root, cfg)
	if f := versionFinding(st); f != nil {
		t.Errorf("version finding on a newer esc: %+v", f)
	}
	for _, n := range builtinSkillNames {
		if f := findingFor(st, ".claude/skills/"+n); f == nil || f.State != Stale {
			t.Errorf("%s: finding = %+v, want stale", n, f)
		}
	}
	planApply(t, root, cfg, false)
	assertSkills(t, root, "v2\n")
	if lp := mustLock(t, root).Pack(config.BuiltinSource, ""); lp == nil || lp.EscVersion != "1.1.0" {
		t.Errorf("lock pack = %+v, want esc_version 1.1.0", lp)
	}
}

func TestBuiltinSameSkillsNoChurn(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	cfg := builtinCfg("skills")
	for _, running := range []string{"0.9.0", "1.2.0"} {
		t.Run(running, func(t *testing.T) {
			root := t.TempDir()
			withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
			planApply(t, root, cfg, false)
			lockBytes := readLockBytes(t, root)
			withBuiltin(t, builtinMapFS("v1\n"), running)
			if st := statusOf(t, root, cfg); !st.Clean() {
				t.Errorf("status = %+v, want clean", st.Findings)
			}
			if err := applyErr(t, root, cfg, false); err != nil {
				t.Errorf("apply err = %v", err)
			}
			if got := readLockBytes(t, root); !bytes.Equal(got, lockBytes) {
				t.Errorf("lockfile changed:\n%s", got)
			}
		})
	}
}

func TestReleaseReplacesDevLock(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	cfg := builtinCfg("skills")
	withBuiltin(t, builtinMapFS("v1\n"), "(devel)")
	planApply(t, root, cfg, false)
	withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
	if err := applyErr(t, root, cfg, false); err != nil {
		t.Fatalf("apply err = %v, want no refusal", err)
	}
	assertSkills(t, root, "v2\n")
	if lp := mustLock(t, root).Pack(config.BuiltinSource, ""); lp == nil || lp.EscVersion != "1.1.0" {
		t.Errorf("lock pack = %+v, want esc_version 1.1.0", lp)
	}
}

func TestDevBuildOnReleaseLockRefuses(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	cfg := builtinCfg("skills")
	for _, running := range []string{"(devel)", "1.2.0-rc.1", "0.1.1-0.20261128064816-fc83a00"} {
		t.Run(running, func(t *testing.T) {
			root := t.TempDir()
			withBuiltin(t, builtinMapFS("v1\n"), "1.1.0")
			planApply(t, root, cfg, false)
			withBuiltin(t, builtinMapFS("v2\n"), running)
			assertRefuses(t, applyErr(t, root, cfg, false), "1.1.0")
			if f := versionFinding(statusOf(t, root, cfg)); f == nil || f.State != VersionBehind {
				t.Errorf("version finding = %+v, want version-behind", f)
			}
		})
	}
}

func TestDevBuildOnDevLockSyncs(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	cfg := builtinCfg("skills")
	withBuiltin(t, builtinMapFS("v1\n"), "(devel)")
	planApply(t, root, cfg, false)
	withBuiltin(t, builtinMapFS("v2\n"), "(devel)")
	if f := findingFor(statusOf(t, root, cfg), ".claude/skills/esc-setup"); f == nil || f.State != Stale {
		t.Errorf("finding = %+v, want stale", f)
	}
	planApply(t, root, cfg, false)
	assertSkills(t, root, "v2\n")
}

func TestBuiltinHostileLock(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	cfg := builtinCfg("skills")
	synced := func() string {
		root := t.TempDir()
		withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
		planApply(t, root, cfg, false)
		return root
	}

	t.Run("future version and another hash", func(t *testing.T) {
		root := synced()
		setBuiltinLock(t, root, func(lp *lockfile.LockPack) { lp.EscVersion, lp.Hash = "99.0.0", "sha256:x" })
		st := statusOf(t, root, cfg)
		if st.Clean() || versionFinding(st) == nil {
			t.Errorf("status = %+v, want unclean with version-behind", st.Findings)
		}
		tree, lockBytes := readTree(t, root), readLockBytes(t, root)
		assertRefuses(t, applyErr(t, root, cfg, false), "99.0.0")
		if !reflect.DeepEqual(readTree(t, root), tree) || !bytes.Equal(readLockBytes(t, root), lockBytes) {
			t.Error("a refused sync wrote something")
		}
		planApply(t, root, cfg, true)
		assertSkills(t, root, "v1\n")
		if lp := mustLock(t, root).Pack(config.BuiltinSource, ""); lp == nil || lp.EscVersion != "1.0.0" {
			t.Errorf("lock pack = %+v, want esc_version 1.0.0", lp)
		}
	})

	t.Run("future version and the real hash", func(t *testing.T) {
		root := synced()
		setBuiltinLock(t, root, func(lp *lockfile.LockPack) { lp.EscVersion = "99.0.0" })
		writeUnder(t, root, ".claude/skills/esc-setup/SKILL.md", "tampered\n")
		st := statusOf(t, root, cfg)
		if f := versionFinding(st); f != nil {
			t.Errorf("version finding = %+v, want none", f)
		}
		if f := findingFor(st, ".claude/skills/esc-setup"); f == nil || f.State != Altered {
			t.Errorf("esc-setup finding = %+v, want altered", f)
		}
		if err := applyErr(t, root, cfg, false); err != nil {
			t.Errorf("apply err = %v, want no refusal", err)
		}
	})

	t.Run("commit on the built-in lock pack", func(t *testing.T) {
		root := synced()
		setBuiltinLock(t, root, func(lp *lockfile.LockPack) { lp.Commit = "abc" })
		t.Setenv("PATH", t.TempDir()) // no git: any git call fails
		plan, err := PlanConfig(context.Background(), root, cfg)
		if err != nil {
			t.Fatalf("plan: %v", err)
		}
		if _, err := StatusFromPlan(context.Background(), root, plan); err != nil {
			t.Errorf("status err = %v", err)
		}
		if _, err := Apply(root, plan, false); err != nil {
			t.Errorf("apply err = %v", err)
		}
	})
}

func TestBuiltinBehind(t *testing.T) {
	lp := func(hash, v string) *lockfile.LockPack {
		return &lockfile.LockPack{Source: config.BuiltinSource, Hash: hash, EscVersion: v}
	}
	cases := []struct {
		name    string
		locked  *lockfile.LockPack
		running string
		want    bool
	}{
		{"no lock pack", nil, "1.0.0", false},
		{"same hash", lp("h", "2.0.0"), "1.0.0", false},
		{"older release", lp("old", "2.0.0"), "1.0.0", true},
		{"newer release", lp("old", "1.0.0"), "2.0.0", false},
		{"same release", lp("old", "1.0.0"), "1.0.0", false},
		{"dev lock", lp("old", "(devel)"), "1.0.0", false},
		{"empty lock version", lp("old", ""), "(devel)", false},
		{"dev running on release lock", lp("old", "1.0.0"), "(devel)", true},
		{"v prefix", lp("old", "v2.0.0"), "1.0.0", true},
	}
	for _, c := range cases {
		if got := builtinBehind(c.locked, "h", c.running); got != c.want {
			t.Errorf("%s: builtinBehind = %v, want %v", c.name, got, c.want)
		}
	}
	err := error(&behindError{locked: "1.2.3"})
	if !errors.Is(err, esc.ErrConstraint) || err.Error() != behindDetail("1.2.3") {
		t.Errorf("behindError = %q, is constraint %v", err, errors.Is(err, esc.ErrConstraint))
	}
	want := "this repo's esc skills were written by esc 1.2.3; upgrade esc to 1.2.3 or later, or run `esc sync --force` to install this binary's skills"
	if behindDetail("1.2.3") != want {
		t.Errorf("behindDetail = %q, want %q", behindDetail("1.2.3"), want)
	}
}

// TestBuiltinNoSkillsTargetRecordsNothing (E4): builtin:esc with a targets
// list that has no skills target plans no built-in artifact. A newer esc's
// sync then records no new built-in version, so an older esc's status is
// clean and its sync does not refuse.
func TestBuiltinNoSkillsTargetRecordsNothing(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	org := config.PackRef{Source: orgPack(t, pack.Constraints{}), Trust: "unsigned"}
	cfg := &config.Config{Schema: config.Schema, Packs: []config.PackRef{{Source: config.BuiltinSource}, org}, Targets: []string{"claude"}}

	t.Run("no prior record", func(t *testing.T) {
		root := t.TempDir()
		withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
		planApply(t, root, cfg, false)
		if lp := mustLock(t, root).Pack(config.BuiltinSource, ""); lp != nil {
			t.Errorf("lock records builtin:esc %+v, want no record", lp)
		}
		withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
		if st := statusOf(t, root, cfg); !st.Clean() {
			t.Errorf("older esc: status = %+v, want clean", st.Findings)
		}
		if err := applyErr(t, root, cfg, false); err != nil {
			t.Errorf("older esc: sync = %v, want no refusal", err)
		}
	})

	t.Run("prior record kept", func(t *testing.T) {
		root := t.TempDir()
		withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
		withSkills := &config.Config{Schema: config.Schema, Packs: cfg.Packs, Targets: []string{"claude", "skills"}}
		planApply(t, root, withSkills, false)
		prior := *mustLock(t, root).Pack(config.BuiltinSource, "")
		withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
		planApply(t, root, cfg, false)
		if lp := mustLock(t, root).Pack(config.BuiltinSource, ""); lp == nil || *lp != prior {
			t.Errorf("lock builtin:esc = %+v, want the prior record %+v", lp, prior)
		}
		withBuiltin(t, builtinMapFS("v0\n"), "0.9.0")
		if st := statusOf(t, root, cfg); !st.Clean() {
			t.Errorf("older esc: status = %+v, want clean", st.Findings)
		}
		if err := applyErr(t, root, cfg, false); err != nil {
			t.Errorf("older esc: sync = %v, want no refusal", err)
		}
	})
}
