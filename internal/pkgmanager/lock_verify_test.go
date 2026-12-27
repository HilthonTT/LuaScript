package pkgmanager

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Install used to accept whatever commit the fetch produced and rewrite the
// lock to match, so the lock file pinned nothing.
func TestInstallRejectsCommitThatDoesNotMatchLock(t *testing.T) {
	f := &fakeFetcher{commits: map[string]string{"github.com/alice/router@pinnedcommit99": "attackercommit"}}
	env := newEnv(t, f)
	m := &Manifest{Dependencies: map[string]string{"router": "github.com/alice/router@v1.0.0"}}
	if err := m.Save(env.manifestPath()); err != nil {
		t.Fatal(err)
	}
	l := &Lock{Packages: map[string]LockEntry{"router": {Source: "github.com/alice/router", Commit: "pinnedcommit99"}}}
	if err := l.Save(env.lockPath()); err != nil {
		t.Fatal(err)
	}

	err := env.Install()
	if err == nil || !strings.Contains(err.Error(), "does not match locked commit") {
		t.Fatalf("Install = %v, want a lock-mismatch error", err)
	}
	if _, statErr := os.Stat(filepath.Join(env.Root, ModulesDir, "router")); statErr == nil {
		t.Error("mismatched checkout was left in lua_modules")
	}
	back, _ := LoadLock(env.lockPath())
	if back.Packages["router"].Commit != "pinnedcommit99" {
		t.Errorf("lock rewritten to %q", back.Packages["router"].Commit)
	}
}

func TestIsCommitID(t *testing.T) {
	if !isCommitID(strings.Repeat("a1", 20)) || isCommitID("v1.0.0") || isCommitID(strings.Repeat("A", 40)) {
		t.Fatal("isCommitID misclassified")
	}
}

type failingFetcher struct{ fakeFetcher }

func (f *failingFetcher) Fetch(spec Spec, destDir string) (string, error) {
	if strings.Contains(spec.Source, "broken") {
		return "", errors.New("network down")
	}
	return f.fakeFetcher.Fetch(spec, destDir)
}

// The installed copy was deleted before the download, so a failed update lost it.
func TestFailedFetchKeepsInstalledPackage(t *testing.T) {
	env := newEnv(t, &failingFetcher{})
	if err := env.Add("github.com/alice/router@v1", "router"); err != nil {
		t.Fatal(err)
	}
	if err := env.Add("github.com/alice/broken", "router"); err == nil {
		t.Fatal("Add succeeded, want the fetch error")
	}
	entries, err := os.ReadDir(filepath.Join(env.Root, ModulesDir))
	if err != nil || len(entries) != 1 || entries[0].Name() != "router" {
		t.Errorf("lua_modules holds %v (%v), want only router", entries, err)
	}
}

func TestInstallSavesLockBeforeLaterFailure(t *testing.T) {
	env := newEnv(t, &failingFetcher{})
	m := &Manifest{Dependencies: map[string]string{"a": "github.com/x/a", "b": "github.com/x/broken"}}
	if err := m.Save(env.manifestPath()); err != nil {
		t.Fatal(err)
	}
	if err := env.Install(); err == nil {
		t.Fatal("Install succeeded, want the fetch error")
	}
	if l, _ := LoadLock(env.lockPath()); l.Packages["a"].Commit == "" {
		t.Error("a was installed but not locked")
	}
}

// Editing the ref in the manifest kept installing the commit locked for the
// old one, and recorded it as the new ref.
func TestInstallFollowsEditedManifest(t *testing.T) {
	f := &fakeFetcher{commits: map[string]string{"github.com/alice/router@v1": "one", "github.com/alice/router@v2": "two"}}
	env := newEnv(t, f)
	if err := env.Add("github.com/alice/router@v1", ""); err != nil {
		t.Fatal(err)
	}
	m, _, _ := LoadManifest(env.manifestPath())
	m.Dependencies["router"] = "github.com/alice/router@v2"
	if err := m.Save(env.manifestPath()); err != nil {
		t.Fatal(err)
	}
	if err := env.Install(); err != nil {
		t.Fatal(err)
	}
	if l, _ := LoadLock(env.lockPath()); l.Packages["router"].Commit != "two" || l.Packages["router"].Ref != "v2" {
		t.Errorf("lock = %+v, want commit two for v2", l.Packages["router"])
	}
}

func TestManifestKeepsUnknownFields(t *testing.T) {
	env := newEnv(t, &fakeFetcher{})
	if err := os.WriteFile(env.manifestPath(), []byte(`{"name":"p","license":"MIT","scripts":{"go":"x"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := env.Add("github.com/alice/router", ""); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(env.manifestPath())
	for _, want := range []string{`"license": "MIT"`, `"go": "x"`, `"router"`, `"name": "p"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("manifest lost %s:\n%s", want, data)
		}
	}
}
