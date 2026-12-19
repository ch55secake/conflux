package release

import (
	"crypto/sha256"
	"fmt"
	"github.com/ch55secake/conflux/internal/observe"
	"io"
	"os"
	"path/filepath"
)

func inventory(dir string, names []string) (map[string]string, error) {
	if len(names) < 2 {
		return nil, fmt.Errorf("missing archive contract")
	}
	checksums := names[len(names)-1]
	result := map[string]string{}
	for _, n := range names {
		if filepath.Base(n) != n || !filepath.IsLocal(n) || result[n] != "" {
			return nil, fmt.Errorf("invalid asset name")
		}
		path := filepath.Join(dir, n)
		info, e := os.Lstat(path)
		if e != nil {
			return nil, e
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("not a file: %s", n)
		}
		f, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		h := sha256.New()
		_, e = io.Copy(h, f)
		_ = f.Close()
		if e != nil {
			return nil, e
		}
		result[n] = fmt.Sprintf("%x", h.Sum(nil))
	}
	b, e := os.ReadFile(filepath.Join(dir, checksums))
	if e != nil {
		return nil, e
	}
	sums := observe.ParseChecksums(b)
	if len(sums) != len(names)-1 {
		return nil, fmt.Errorf("manifest inventory mismatch")
	}
	for _, n := range names[:len(names)-1] {
		if sums[n] != result[n] {
			return nil, fmt.Errorf("invalid checksum %s", n)
		}
	}
	return result, nil
}
