package brew

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCheckout(t *testing.T) {
	dir := t.TempDir()
	remote := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(string(b), e)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	git("config", "user.email", "ci@example.com")
	git("config", "user.name", "ci")
	git("config", "commit.gpgsign", "false")
	git("init", "--bare", remote)
	git("remote", "add", "origin", remote)
	if e := os.Mkdir(dir+"/Formula", 0755); e != nil {
		t.Fatal(e)
	}
	const file = "Formula/app.rb"
	if e := os.WriteFile(dir+"/"+file, []byte("original"), 0600); e != nil {
		t.Fatal(e)
	}
	git("add", file)
	git("commit", "-m", "initial")
	git("push", "origin", "main")
	h := Head{Base: git("rev-parse", "HEAD")}
	count := 0
	c := Checkout{Dir: dir, Remote: remote, Read: func(context.Context, string) (Head, error) { return h, nil }, Submit: func(_ context.Context, p Proposal, sha string) (int, error) {
		if h.Number == 0 {
			count++
			h.Number = 9
		}
		h.Commit = sha
		h.Version = p.Target
		h.Owner = p.Owner
		return h.Number, nil
	}}
	for _, v := range []string{"1.0.1", "1.0.2"} {
		h.Latest = v
		p := Proposal{"automation/app", "a/app", v, h, map[string]string{file: v}}
		validate := c.Validate(func(context.Context, ...string) (string, error) {
			b, e := os.ReadFile(dir + "/" + file)
			if e != nil || string(b) != v {
				t.Fatal("not staged")
			}
			return v, nil
		}, []Package{{"app", file, []string{"app", "--version"}, v}})
		if n, e := p.Apply(t.Context(), c, validate); e != nil || n != 9 {
			t.Fatal(n, e)
		}
		if git("show", h.Commit+":"+file) != v || git("status", "--porcelain") != "" || count != 1 {
			t.Fatal(h)
		}
		if _, e := c.CompareAndPropose(t.Context(), p); e == nil {
			t.Fatal("stale write")
		}
	}
}
