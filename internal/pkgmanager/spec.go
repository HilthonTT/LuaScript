package pkgmanager

import (
	"fmt"
	"path"
	"strings"
	"unicode"
)

type Spec struct {
	Source string
	Ref    string
}

func ParseSpec(s string) (Spec, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Spec{}, fmt.Errorf("empty package spec")
	}
	if strings.Contains(s, "://") || strings.HasPrefix(s, "git@") {
		return Spec{}, fmt.Errorf("spec %q must be a host/path (e.g. github.com/user/repo@v1), not a URL", s)
	}
	source, ref := s, ""
	if at := strings.LastIndex(s, "@"); at >= 0 {
		source, ref = s[:at], s[at+1:]
	}
	source = strings.Trim(source, "/")
	if source == "" {
		return Spec{}, fmt.Errorf("spec %q has no package path", s)
	}
	if !strings.Contains(source, "/") {
		return Spec{}, fmt.Errorf("spec %q must include a path (e.g. github.com/user/repo)", s)
	}
	// The source becomes part of a URL, which must not lead anywhere else.
	for _, segment := range strings.Split(source, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return Spec{}, fmt.Errorf("spec %q has an empty, '.' or '..' path segment", s)
		}
	}
	for _, r := range source {
		if !unicode.IsPrint(r) || strings.ContainsRune(` \?#%@`, r) {
			return Spec{}, fmt.Errorf("invalid character %q in spec %q", r, s)
		}
	}
	return Spec{Source: source, Ref: ref}, nil
}

func (s Spec) String() string {
	if s.Ref == "" {
		return s.Source
	}
	return s.Source + "@" + s.Ref
}

func (s Spec) DefaultName() string {
	return strings.TrimSuffix(path.Base(s.Source), ".git")
}

func (s Spec) CloneURL() string {
	return "https://" + strings.TrimSuffix(s.Source, ".git") + ".git"
}
