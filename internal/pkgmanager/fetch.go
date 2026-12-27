package pkgmanager

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Fetcher interface {
	Fetch(spec Spec, destDir string) (commit string, err error)
}

type GitFetcher struct{}

// Fetch clones spec into destDir, which must not exist yet. After an error the
// caller removes what is left there.
func (GitFetcher) Fetch(spec Spec, destDir string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", fmt.Errorf("git not found on PATH — it is required to fetch packages")
	}
	if err := validateRef(spec.Ref); err != nil {
		return "", err
	}
	url := spec.CloneURL()
	shallow := []string{"clone", "--depth", "1"}
	if spec.Ref != "" {
		shallow = append(shallow, "--branch", spec.Ref)
	}

	// A full commit SHA goes straight to checkout: `clone --branch <sha>`
	// would resolve a branch or tag that happens to carry that name.
	pinned := isCommitID(spec.Ref)
	var err error
	if !pinned {
		_, err = git(append(shallow, url, destDir)...)
	}
	if pinned || err != nil && spec.Ref != "" {
		if err := os.RemoveAll(destDir); err != nil {
			return "", err
		}
		if _, err = git("clone", url, destDir); err == nil {
			checkout := []string{"-C", destDir, "checkout", "--quiet", spec.Ref, "--"}
			if pinned {
				checkout = []string{"-C", destDir, "checkout", "--quiet", "--detach", spec.Ref + "^{commit}", "--"}
			}
			if _, err := git(checkout...); err != nil {
				return "", fmt.Errorf("git checkout %s: %w", spec.Ref, err)
			}
		}
	}
	if err != nil {
		return "", fmt.Errorf("git clone %s: %w", url, err)
	}

	commit, err := git("-C", destDir, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	if err := os.RemoveAll(filepath.Join(destDir, ".git")); err != nil {
		return "", fmt.Errorf("removing .git from %s: %w", destDir, err)
	}
	return strings.TrimSpace(commit), nil
}

// isCommitID reports whether ref is a full SHA-1 or SHA-256 object name.
func isCommitID(ref string) bool {
	if len(ref) != 40 && len(ref) != 64 {
		return false
	}
	for _, r := range ref {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

func validateRef(ref string) error {
	if strings.HasPrefix(ref, "-") {
		return fmt.Errorf("invalid ref %q: must not begin with '-'", ref)
	}
	for _, r := range ref {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '_', r == '-', r == '/', r == '+', r == '~', r == '^', r == '@':
		default:
			return fmt.Errorf("invalid character %q in ref %q", r, ref)
		}
	}
	return nil
}

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return string(out), err
}
