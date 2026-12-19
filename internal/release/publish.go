package release

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ch55secake/conflux/internal/ledger"
)

type GitHub struct {
	Client        *http.Client
	Token         string
	Progress      func(action, name string)
	GenerateNotes bool
	Title         string
}
type upload struct {
	ID                  int64
	Name, Digest, State string
}
type remote struct {
	ID                int64
	Draft, Prerelease bool
	Tag               string `json:"tag_name"`
	Target            string `json:"target_commitish"`
	Assets            []upload
}

func (g GitHub) request(ctx context.Context, method, endpoint string, body io.Reader, result any) error {
	req, e := http.NewRequestWithContext(ctx, method, endpoint, body)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Content-Type", "application/json")
	if req.URL.Host == "uploads.github.com" {
		req.Header.Set("Content-Type", "application/octet-stream")
		// GitHub's asset endpoint requires Content-Length, not chunked transfer.
		if f, ok := body.(*os.File); ok {
			info, err := f.Stat()
			if err != nil {
				return err
			}
			req.ContentLength = info.Size()
		}
	}
	w, stream := result.(io.Writer)
	if stream {
		req.Header.Set("Accept", "application/octet-stream")
	}
	res, e := g.Client.Do(req)
	if e != nil {
		return e
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s", method, req.URL.Path, res.Status)
	}
	if stream {
		_, e = io.Copy(w, res.Body)
		return e
	}
	return json.NewDecoder(res.Body).Decode(result)
}
func (g GitHub) Publish(ctx context.Context, m ledger.Manifest, dir, notes string) error {
	if e := m.Check(dir); e != nil {
		return e
	}
	return g.publish(ctx, m, dir, notes)
}

// PublishSource is for libraries and container projects with no binary uploads.
func (g GitHub) PublishSource(ctx context.Context, m ledger.Manifest, notes string) error {
	if len(m.Assets) != 0 || len(m.Expected) != 0 || len(m.Commit) != 40 {
		return fmt.Errorf("invalid source-only release")
	}
	return g.publish(ctx, m, "", notes)
}

func (g GitHub) publish(ctx context.Context, m ledger.Manifest, dir, notes string) error {
	progress := g.Progress
	if progress == nil {
		progress = func(string, string) {}
	}
	if !strings.HasPrefix(m.Tag, "v") || Channel(m.Channel, m.Tag[1:]) != nil {
		return fmt.Errorf("invalid channel tag")
	}
	if g.Token == "" || g.Client == nil || strings.Count(m.Repository, "/") != 1 || strings.ContainsAny(m.Repository, "?#%") || strings.Contains(m.Repository, "..") {
		return fmt.Errorf("invalid GitHub settings")
	}
	root := "https://api.github.com/repos/" + m.Repository
	var pinned string
	checkTag := func() error {
		var ref struct{ Object struct{ SHA, Type string } }
		if e := g.request(ctx, "GET", root+"/git/ref/tags/"+url.PathEscape(m.Tag), nil, &ref); e != nil {
			return e
		}
		if pinned != "" && pinned != ref.Object.SHA {
			return fmt.Errorf("remote tag changed")
		}
		pinned = ref.Object.SHA
		if ref.Object.Type == "tag" {
			var annotated struct{ Object struct{ SHA, Type string } }
			if e := g.request(ctx, "GET", root+"/git/tags/"+pinned, nil, &annotated); e != nil {
				return e
			}
			ref = annotated
		}
		if ref.Object.Type != "commit" || ref.Object.SHA != m.Commit {
			return fmt.Errorf("remote tag mismatch")
		}
		return nil
	}
	if e := checkTag(); e != nil {
		return e
	}
	var r remote
	for page := 1; ; page++ {
		var list []remote
		if e := g.request(ctx, "GET", fmt.Sprintf("%s/releases?per_page=100&page=%d", root, page), nil, &list); e != nil {
			return e
		}
		for _, item := range list {
			if item.Tag == m.Tag {
				if r.ID != 0 {
					return fmt.Errorf("duplicate release")
				}
				r = item
			}
		}
		if len(list) < 100 {
			break
		}
	}
	pre := m.Channel != "stable"
	if r.ID == 0 {
		title := g.Title
		if title == "" {
			title = m.Tag
		}
		body, _ := json.Marshal(map[string]any{"tag_name": m.Tag, "target_commitish": m.Commit, "draft": true, "prerelease": pre, "body": notes, "name": title, "generate_release_notes": g.GenerateNotes})
		if e := g.request(ctx, "POST", root+"/releases", strings.NewReader(string(body)), &r); e != nil {
			return e
		}
		if !r.Draft {
			return fmt.Errorf("expected draft")
		}
		progress("draft", m.Tag)
	}
	if r.ID <= 0 || r.Tag != m.Tag || r.Prerelease != pre {
		return fmt.Errorf("release metadata mismatch")
	}
	if r.Draft && len(r.Target) == 40 && r.Target != m.Commit {
		return fmt.Errorf("draft targets a different commit")
	}
	endpoint := fmt.Sprintf("%s/releases/%d", root, r.ID)
	seen := map[string]bool{}
	for _, a := range r.Assets {
		if seen[a.Name] || m.Assets[a.Name] == "" || a.Digest != "sha256:"+m.Assets[a.Name] {
			return fmt.Errorf("unexpected or changed asset %s", a.Name)
		}
		seen[a.Name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(m.Assets)) {
		if seen[name] {
			progress("reusing", name)
			continue
		}
		if !r.Draft {
			return fmt.Errorf("incomplete published release")
		}
		f, e := os.Open(filepath.Join(dir, name))
		if e != nil {
			return e
		}
		var a upload
		e = g.request(ctx, "POST", strings.Replace(endpoint, "api.github.com", "uploads.github.com", 1)+"/assets?name="+url.QueryEscape(name), f, &a)
		_ = f.Close()
		if e != nil {
			return e
		}
		if a.Name != name || a.State != "uploaded" {
			return fmt.Errorf("incomplete upload %s", name)
		}
		progress("uploaded", name)
	}
	var fresh remote
	if e := g.request(ctx, "GET", endpoint, nil, &fresh); e != nil {
		return e
	}
	if fresh.ID != r.ID || fresh.Tag != m.Tag || fresh.Prerelease != pre || fresh.Draft != r.Draft || len(fresh.Assets) != len(m.Assets) {
		return fmt.Errorf("remote inventory changed")
	}
	verified := map[string]string{}
	for _, a := range fresh.Assets {
		if a.ID <= 0 || a.State != "uploaded" || m.Assets[a.Name] == "" || a.Digest != "sha256:"+m.Assets[a.Name] {
			return fmt.Errorf("invalid upload %s", a.Name)
		}
		h := sha256.New()
		if e := g.request(ctx, "GET", fmt.Sprintf("%s/releases/assets/%d", root, a.ID), nil, h); e != nil {
			return e
		}
		verified[a.Name] = fmt.Sprintf("%x", h.Sum(nil))
		if verified[a.Name] != m.Assets[a.Name] {
			return fmt.Errorf("downloaded asset mismatch: %s", a.Name)
		}
		progress("verified", a.Name)
	}
	if !maps.Equal(m.Assets, verified) {
		return fmt.Errorf("downloaded asset mismatch")
	}
	if e := checkTag(); e != nil {
		return e
	}
	if !fresh.Draft {
		return nil
	}
	var published remote
	if e := g.request(ctx, "PATCH", endpoint, strings.NewReader(`{"draft":false}`), &published); e != nil {
		return e
	}
	if published.ID != r.ID || published.Draft || published.Tag != m.Tag {
		return fmt.Errorf("publication unconfirmed")
	}
	return nil
}
