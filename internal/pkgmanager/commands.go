package pkgmanager

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Env struct {
	Root    string
	Fetcher Fetcher
	Logf    func(format string, args ...any)
}

func (e *Env) log(format string, args ...any) {
	if e.Logf != nil {
		e.Logf(format, args...)
	}
}

func (e *Env) manifestPath() string { return filepath.Join(e.Root, ManifestName) }
func (e *Env) lockPath() string     { return filepath.Join(e.Root, LockName) }
func (e *Env) moduleDir(name string) string {
	return filepath.Join(e.Root, ModulesDir, name)
}

func (e *Env) Add(specStr, name string) error {
	spec, err := ParseSpec(specStr)
	if err != nil {
		return err
	}
	if name == "" {
		name = spec.DefaultName()
	}
	if err := validName(name); err != nil {
		return err
	}
	manifest, _, err := LoadManifest(e.manifestPath())
	if err != nil {
		return err
	}
	lock, err := LoadLock(e.lockPath())
	if err != nil {
		return err
	}

	entry, err := e.fetch(spec, name, "")
	if err != nil {
		return err
	}
	manifest.Dependencies[name] = spec.String()
	lock.Packages[name] = entry
	if err := e.save(manifest, lock); err != nil {
		return err
	}
	e.log("added %s as '%s' (%s)", spec.String(), name, shortCommit(entry.Commit))
	return nil
}

func (e *Env) save(manifest *Manifest, lock *Lock) error {
	if err := manifest.Save(e.manifestPath()); err != nil {
		return err
	}
	return lock.Save(e.lockPath())
}

func (e *Env) Install() error {
	manifest, found, err := LoadManifest(e.manifestPath())
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("no %s in %s — run `luascript pkg add <spec>` first", ManifestName, e.Root)
	}
	lock, err := LoadLock(e.lockPath())
	if err != nil {
		return err
	}

	for _, name := range slices.Sorted(maps.Keys(manifest.Dependencies)) {
		spec, err := ParseSpec(manifest.Dependencies[name])
		if err != nil {
			return fmt.Errorf("dependency %q: %w", name, err)
		}
		if err := validName(name); err != nil {
			return err
		}

		// The lock pins what the manifest asked for when it was written. Once
		// the manifest names another source or ref, the pin no longer applies.
		locked, ok := lock.Packages[name]
		changed := ok && !locked.pins(spec)
		if _, statErr := os.Stat(e.moduleDir(name)); statErr == nil && !changed {
			e.log("up to date: %s", name)
			continue
		}
		if changed {
			locked = LockEntry{}
		}

		entry, err := e.fetch(spec, name, locked.Commit)
		if err != nil {
			return err
		}
		lock.Packages[name] = entry
		// Saved each time, so that a later failure does not unpin this one.
		if err := lock.Save(e.lockPath()); err != nil {
			return err
		}
		e.log("installed %s (%s)", name, shortCommit(entry.Commit))
	}
	return lock.Save(e.lockPath())
}

func (e *Env) Remove(name string) error {
	if err := validName(name); err != nil {
		return err
	}
	manifest, _, err := LoadManifest(e.manifestPath())
	if err != nil {
		return err
	}
	lock, err := LoadLock(e.lockPath())
	if err != nil {
		return err
	}

	if err := os.RemoveAll(e.moduleDir(name)); err != nil {
		return fmt.Errorf("removing %s: %w", e.moduleDir(name), err)
	}
	delete(manifest.Dependencies, name)
	delete(lock.Packages, name)

	if err := e.save(manifest, lock); err != nil {
		return err
	}
	e.log("removed %s", name)
	return nil
}

// fetch downloads spec, at the commit locked if there is one, and only then
// replaces the installed copy, so a failure leaves that untouched.
func (e *Env) fetch(spec Spec, name, locked string) (LockEntry, error) {
	fail := func(err error) (LockEntry, error) { return LockEntry{}, err }
	modules := filepath.Join(e.Root, ModulesDir)
	if err := os.MkdirAll(modules, 0o755); err != nil {
		return fail(err)
	}
	tmp, err := os.MkdirTemp(modules, ".fetch-*")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(tmp)

	from := spec
	if locked != "" {
		from.Ref = locked
	}
	e.log("fetching %s ...", from.String())
	checkout := filepath.Join(tmp, name)
	commit, err := e.Fetcher.Fetch(from, checkout)
	if err != nil {
		return fail(err)
	}
	// The lock file pins an exact commit. If the fetch resolved to anything
	// else (e.g. upstream created a branch named after the pinned SHA), refuse
	// it rather than silently re-pinning the lock to what the remote served.
	if locked != "" && commit != locked {
		return fail(fmt.Errorf("dependency %q: fetched commit %s does not match locked commit %s",
			name, shortCommit(commit), shortCommit(locked)))
	}
	if err := os.RemoveAll(e.moduleDir(name)); err != nil {
		return fail(fmt.Errorf("clearing %s: %w", e.moduleDir(name), err))
	}
	if err := os.Rename(checkout, e.moduleDir(name)); err != nil {
		return fail(err)
	}
	return LockEntry{Source: spec.Source, Ref: spec.Ref, URL: spec.CloneURL(), Commit: commit}, nil
}

var nameRe = regexp.MustCompile(`^[\pL\pN_][\pL\pN._-]*$`)

// validName accepts names that are one path segment on every system: no
// separators, no drive or stream colon, and no trailing dot, which Windows
// drops.
func validName(name string) error {
	if name == "" {
		return fmt.Errorf("empty package name")
	}
	if !nameRe.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		return fmt.Errorf("invalid package name %q: must be a single path segment", name)
	}
	return nil
}

func shortCommit(c string) string {
	if len(c) > 12 {
		return c[:12]
	}
	if c == "" {
		return "unknown"
	}
	return c
}
