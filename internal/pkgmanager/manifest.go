package pkgmanager

import (
	"encoding/json"
	"fmt"
	"os"
)

const ManifestName = "luascript.json"

const LockName = "luascript-lock.json"

const ModulesDir = "lua_modules"

type Manifest struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Dependencies map[string]string `json:"dependencies"`

	extra map[string]json.RawMessage // fields this version does not know
}

func (m *Manifest) UnmarshalJSON(data []byte) error {
	type known Manifest
	if err := json.Unmarshal(data, (*known)(m)); err != nil {
		return err
	}
	if err := json.Unmarshal(data, &m.extra); err != nil {
		return err
	}
	for _, name := range []string{"name", "version", "dependencies"} {
		delete(m.extra, name)
	}
	return nil
}

func (m *Manifest) MarshalJSON() ([]byte, error) {
	type known Manifest
	data, err := json.Marshal((*known)(m))
	if err != nil || len(m.extra) == 0 {
		return data, err
	}
	extra, err := json.Marshal(m.extra)
	if err != nil {
		return nil, err
	}
	data[len(data)-1] = ','
	return append(data, extra[1:]...), nil
}

func LoadManifest(path string) (*Manifest, bool, error) {
	m := &Manifest{}
	found, err := readJSON(path, m)
	if err != nil {
		return nil, false, err
	}
	if m.Dependencies == nil {
		m.Dependencies = map[string]string{}
	}
	return m, found, nil
}

func (m *Manifest) Save(path string) error {
	return writeJSON(path, m)
}

// readJSON leaves v alone when there is no file at path.
func readJSON(path string, v any) (found bool, err error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
