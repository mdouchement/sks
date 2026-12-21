package sum

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"go.yaml.in/yaml/v4"
)

type Entry struct {
	Revision string   `yaml:"revision"`
	Files    []string `yaml:"files"`
}

type Sum map[string]Entry

func Load(path string) (Sum, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Sum{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read sum: %w", err)
	}

	s := Sum{}
	if len(bytes.TrimSpace(data)) == 0 {
		return s, nil
	}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("parse sum %s: %w", path, err)
	}

	if s == nil {
		s = Sum{}
	}

	for repo, e := range s {
		e.Files = normalizeFiles(e.Files)
		s[repo] = e
	}

	return s, nil
}

// normalizeFiles returns the slash paths the sum stores: an anchored path with a
// leading "/" and "/" separators, so the file stays portable across platforms.
func normalizeFiles(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, f := range in {
		if f == "" {
			continue
		}

		if f[0] != '/' {
			f = "/" + f
		}
		if seen[f] {
			continue
		}

		seen[f] = true
		out = append(out, f)
	}

	sort.Strings(out)
	return out
}

func (s Sum) Save(path string) error {
	for repo, e := range s {
		e.Files = normalizeFiles(e.Files)
		s[repo] = e
	}

	data, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Errorf("encode sum: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".sks.sum-*")
	if err != nil {
		return err
	}

	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmpName, path)
}

func (s Sum) OwnedFiles() map[string]bool {
	owned := map[string]bool{}
	for _, e := range s {
		for _, f := range e.Files {
			owned[f] = true
		}
	}

	return owned
}
