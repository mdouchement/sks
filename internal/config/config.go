package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mdouchement/upathex"
	"go.yaml.in/yaml/v4"
)

type Skill struct {
	Repo  string   `yaml:"repo"`
	Files []string `yaml:"files"`
}

type Config struct {
	Destinations []string `yaml:"destinations"`
	Skills       []Skill  `yaml:"skills"`
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	if len(bytes.TrimSpace(data)) == 0 {
		return Config{}, fmt.Errorf("config %s: empty file", path)
	}

	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	if len(c.Destinations) == 0 {
		return Config{}, fmt.Errorf("config %s: no destinations", path)
	}

	for i, d := range c.Destinations {
		if strings.TrimSpace(d) == "" {
			return Config{}, fmt.Errorf("config %s: destinations[%d]: empty path", path, i)
		}
	}

	for i, s := range c.Skills {
		if s.Repo == "" {
			return Config{}, fmt.Errorf("config %s: skills[%d]: empty repo", path, i)
		}

		if len(s.Files) == 0 {
			return Config{}, fmt.Errorf("config %s: skills[%d] (%s): no files", path, i, s.Repo)
		}
	}

	return c, nil
}

// ExpandPath expands environment variables and a leading ~, then returns a
// cleaned absolute path. An undefined variable or a relative path is an error.
func ExpandPath(p string) (string, error) {
	expanded, err := expandEnv(p)
	if err != nil {
		return "", err
	}

	expanded, err = upathex.ExpandTilde(expanded)
	if err != nil {
		return "", err
	}

	if !filepath.IsAbs(expanded) {
		return "", fmt.Errorf("path %q is not absolute", expanded)
	}

	return filepath.Clean(expanded), nil
}

// expandEnv rejects an unset variable instead of silently expanding it to "".
func expandEnv(p string) (string, error) {
	var missing string
	out := os.Expand(p, func(name string) string {
		v, ok := os.LookupEnv(name)
		if !ok && missing == "" {
			missing = name
		}

		return v
	})

	if missing != "" {
		return "", fmt.Errorf("undefined environment variable %q in %q", missing, p)
	}

	return out, nil
}

func (c Config) ExpandedDestinations() ([]string, error) {
	out := make([]string, 0, len(c.Destinations))
	for _, d := range c.Destinations {
		e, err := ExpandPath(d)
		if err != nil {
			return nil, fmt.Errorf("destination %q: %w", d, err)
		}
		out = append(out, e)
	}

	return out, nil
}

// MergedSkills groups entries by repo, preserving first-seen order and
// concatenating their file patterns.
func (c Config) MergedSkills() []Skill {
	var order []string
	byRepo := map[string][]string{}
	for _, s := range c.Skills {
		if _, ok := byRepo[s.Repo]; !ok {
			order = append(order, s.Repo)
		}

		byRepo[s.Repo] = append(byRepo[s.Repo], s.Files...)
	}

	out := make([]Skill, 0, len(order))
	for _, r := range order {
		out = append(out, Skill{Repo: r, Files: byRepo[r]})
	}

	return out
}
