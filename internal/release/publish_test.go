package release

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAnnotatedSourceRelease(t *testing.T) {
	m := ledger.Manifest{Repository: "org/sdk", Tag: "v1.0.0", Channel: "stable", Commit: strings.Repeat("b", 40)}
	tag := strings.Repeat("a", 40)
	reads, writes := 0, 0
	g := GitHub{Token: "fixture", Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch strings.TrimPrefix(r.URL.Path, "/repos/org/sdk/") {
		case "git/ref/tags/v1.0.0":
			reads++
			if reads == 2 {
				tag = strings.Repeat("c", 40)
			}
			body = fmt.Sprintf(`{"object":{"type":"tag","sha":%q}}`, tag)
		case "git/tags/" + tag:
			body = fmt.Sprintf(`{"object":{"type":"commit","sha":%q}}`, m.Commit)
		case "releases":
			body = `[{"id":1,"tag_name":"v1.0.0","draft":true}]`
		case "releases/1":
			if r.Method == "PATCH" {
				writes++
			}
			body = `{"id":1,"tag_name":"v1.0.0","draft":true}`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	if err := g.PublishSource(t.Context(), m, ""); err == nil || !strings.Contains(err.Error(), "tag changed") || writes != 0 {
		t.Fatal(err, writes)
	}
}
func TestPublish(t *testing.T) {
	dir := t.TempDir()
	m := ledger.Manifest{Schema: 1, Repository: "a/b", Commit: strings.Repeat("a", 40), Tag: "v1.0.0", Channel: "stable", Builder: "local", Assets: map[string]string{}}
	for _, n := range []string{"a", "b"} {
		if e := os.WriteFile(dir+"/"+n, []byte(n), 0600); e != nil {
			t.Fatal(e)
		}
		m.Assets[n] = fmt.Sprintf("%x", sha256.Sum256([]byte(n)))
	}
	var draft remote
	writes := 0
	corrupt := true
	g := GitHub{Token: "fixture", Client: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(req.URL.Path, "/repos/a/b/")
		var value any
		raw := ""
		if req.Method != "GET" {
			writes++
		}
		switch {
		case path == "git/ref/tags/v1.0.0":
			value = map[string]any{"object": map[string]string{"sha": m.Commit, "type": "commit"}}
		case path == "releases" && req.Method == "GET":
			value = []remote{}
			if draft.ID != 0 {
				value = []remote{draft}
			}
		case path == "releases" && req.Method == "POST":
			if e := json.NewDecoder(req.Body).Decode(&draft); e != nil || !draft.Draft {
				t.Fatal(e)
			}
			draft.ID = 7
			value = draft
		case path == "releases/7/assets" && req.Method == "POST":
			n := req.URL.Query().Get("name")
			if req.ContentLength != int64(len(n)) {
				t.Fatalf("wrong upload length for %s: %d", n, req.ContentLength)
			}
			if n == "b" && writes == 3 {
				return nil, fmt.Errorf("upload interrupted")
			}
			data, e := io.ReadAll(req.Body)
			if e != nil || string(data) != n || !draft.Draft {
				t.Fatal(n, e)
			}
			a := upload{int64(len(draft.Assets) + 1), n, "sha256:" + m.Assets[n], "uploaded"}
			draft.Assets = append(draft.Assets, a)
			value = a
		case strings.HasPrefix(path, "releases/assets/"):
			raw = "a"
			if strings.HasSuffix(path, "2") {
				raw = "b"
			}
			if corrupt {
				raw = "changed"
			}
		case path == "releases/7" && req.Method == "PATCH":
			draft.Draft = false
			value = draft
		case path == "releases/7":
			value = draft
		default:
			t.Fatal(req)
		}
		if raw == "" {
			b, _ := json.Marshal(value)
			raw = string(b)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}}
	publish := func() error { return g.Publish(t.Context(), m, dir, "notes") }
	if publish() == nil || !draft.Draft || len(draft.Assets) != 1 {
		t.Fatal("interruption")
	}
	if publish() == nil || !draft.Draft || len(draft.Assets) != 2 {
		t.Fatal("corruption")
	}
	corrupt = false
	if e := publish(); e != nil || draft.Draft {
		t.Fatal(e)
	}
	before := writes
	if e := publish(); e != nil || writes != before {
		t.Fatal(e)
	}
	draft.Assets = draft.Assets[:1]
	if publish() == nil || writes != before {
		t.Fatal("published bytes mutated")
	}
}
