package pkgmanager

type Lock struct {
	Packages map[string]LockEntry `json:"packages"`
}

type LockEntry struct {
	Source string `json:"source"`
	Ref    string `json:"ref,omitempty"`
	URL    string `json:"url"`
	Commit string `json:"commit"`
}

// pins reports whether the entry was made for spec. Entries without a ref
// predate its recording.
func (l LockEntry) pins(spec Spec) bool {
	return l.Source == spec.Source && (l.Ref == "" || l.Ref == spec.Ref)
}

func LoadLock(path string) (*Lock, error) {
	l := &Lock{}
	if _, err := readJSON(path, l); err != nil {
		return nil, err
	}
	if l.Packages == nil {
		l.Packages = map[string]LockEntry{}
	}
	return l, nil
}

func (l *Lock) Save(path string) error {
	return writeJSON(path, l)
}
