package observe

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"slices"
)

type Download func(id int64, w io.Writer) error

func Stream(ctx context.Context, repo string) Download {
	return func(id int64, w io.Writer) error {
		cmd := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", "--method", "GET", fmt.Sprintf("repos/%s/releases/assets/%d", repo, id), "-H", "Accept: application/octet-stream")
		cmd.Stdout = w
		return cmd.Run()
	}
}
func (c Config) Verify(s Snapshot, get Download, verified func(string)) Report {
	r := c.Evaluate(s)
	if r.Integrity != "consistent" {
		return r
	}
	for _, n := range slices.Sorted(maps.Keys(s.Assets)) {
		h := sha256.New()
		id := s.AssetIDs[n]
		if id <= 0 {
			return Report{r.Publication, "unknown", "unknown", "blocked", "missing asset ID: " + n}
		}
		if e := get(id, h); e != nil {
			return Report{r.Publication, "unknown", "unknown", "blocked", fmt.Sprintf("%s: %v", n, e)}
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != s.Assets[n] {
			return Report{r.Publication, "failed", "unknown", "blocked", "checksum mismatch: " + n}
		}
		if verified != nil {
			verified(n)
		}
	}
	r.Integrity = "verified"
	return r
}
