// Package ledger stores portable release records beside, never inside, asset directories.
package ledger

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const Schema = 1

type Event struct {
	Stage, State, Detail string
	At                   time.Time
}
type Manifest struct {
	Expected                                  []string `json:",omitempty"`
	Schema                                    int
	Repository, Tag, Commit, Channel, Builder string
	Assets                                    map[string]string
	Events                                    []Event
}

var hash = regexp.MustCompile(`^[a-f0-9]{64}$`)
var commit = regexp.MustCompile(`^[a-f0-9]{40}$`)

func (m Manifest) validate() error {
	if m.Schema != Schema || m.Repository == "" || m.Tag == "" || !commit.MatchString(m.Commit) || m.Channel == "" || m.Builder == "" {
		return fmt.Errorf("unsupported or incomplete release manifest")
	}
	for n, d := range m.Assets {
		if !filepath.IsLocal(n) || filepath.Base(n) != n || !hash.MatchString(d) {
			return fmt.Errorf("invalid asset %q", n)
		}
	}
	for i, e := range m.Events {
		if e.Stage == "" || e.State == "" || e.At.IsZero() || i > 0 && e.At.Before(m.Events[i-1].At) {
			return fmt.Errorf("invalid event %d", i)
		}
	}
	return nil
}
func Read(path string) (Manifest, error) {
	var m Manifest
	b, e := os.ReadFile(path)
	if e != nil {
		return m, e
	}
	if e = json.Unmarshal(b, &m); e != nil {
		return m, e
	}
	return m, m.validate()
}

// Save atomically replaces one snapshot. Callers serialize writers per release.
func (m Manifest) Save(path string) error {
	if e := m.validate(); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".manifest-*")
	if e != nil {
		return e
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if e = json.NewEncoder(f).Encode(m); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func (m Manifest) Check(dir string) error {
	if e := m.validate(); e != nil {
		return e
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	if len(files) == 0 || len(files) != len(m.Assets) {
		return fmt.Errorf("inventory mismatch")
	}
	for _, entry := range files {
		n := entry.Name()
		info, e := entry.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || m.Assets[n] == "" {
			return fmt.Errorf("unexpected asset %q", n)
		}
		f, e := os.Open(filepath.Join(dir, n))
		if e != nil {
			return e
		}
		h := sha256.New()
		_, e = io.Copy(h, f)
		if closeErr := f.Close(); e == nil {
			e = closeErr
		}
		if e != nil {
			return e
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != m.Assets[n] {
			return fmt.Errorf("changed asset %q", n)
		}
	}
	return nil
}
