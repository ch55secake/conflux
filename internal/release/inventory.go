package release

import (
	"crypto/sha256"
	"fmt"
	"github.com/ch55secake/conflux/internal/observe"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func hashFiles(dir string, names []string) (map[string]string, error) {
	result := map[string]string{}
	for _, n := range names {
		if filepath.Base(n) != n || !filepath.IsLocal(n) || result[n] != "" || strings.ContainsAny(n, " \r\n\t\\") {
			return nil, fmt.Errorf("invalid asset name")
		}
		path := filepath.Join(dir, n)
		info, e := os.Lstat(path)
		if e != nil {
			return nil, e
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("expected nonempty regular file: %s", n)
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
	return result, nil
}

func inventory(dir string, names []string) (map[string]string, error) {
	if len(names) < 2 {
		return nil, fmt.Errorf("missing archive contract")
	}
	checksums := names[len(names)-1]
	result, e := hashFiles(dir, names)
	if e != nil {
		return nil, e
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

// Handoff accepts only the files declared by the caller's release contract.
// Never regenerate an existing checksum list, especially one already signed.
func Handoff(c observe.Config, tag, dir string) (map[string]string, error) {
	names := slices.Sorted(maps.Keys(c.Names(tag)))
	if c.Artifacts.GitHubDigests {
		return hashFiles(dir, names)
	}
	sums := c.Artifacts.Checksums
	sig := c.Artifacts.Signature
	if filepath.Base(sums) != sums || !filepath.IsLocal(sums) || slices.Contains(names, sums) || slices.Contains(names, sig) {
		return nil, fmt.Errorf("invalid checksum inventory")
	}
	if sig == "" {
		if _, err := os.Lstat(filepath.Join(dir, sums)); os.IsNotExist(err) {
			digests, err := hashFiles(dir, names)
			if err != nil {
				return nil, err
			}
			var b strings.Builder
			for _, n := range names {
				fmt.Fprintf(&b, "%s  %s\n", digests[n], n)
			}
			f, err := os.OpenFile(filepath.Join(dir, sums), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
			if err != nil {
				return nil, err
			}
			_, err = f.WriteString(b.String())
			closeErr := f.Close()
			if err != nil {
				return nil, err
			}
			if closeErr != nil {
				return nil, closeErr
			}
		}
	}
	result, err := inventory(dir, append(names, sums))
	if err != nil {
		return nil, err
	}
	if sig != "" {
		signature, err := hashFiles(dir, []string{sig})
		if err != nil {
			return nil, err
		}
		maps.Copy(result, signature)
	}
	return result, nil
}
