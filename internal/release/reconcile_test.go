package release

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Model the GitHub state independently from the checkout. In particular a
// draft or an existing tag must not consume the pending approval.
func TestReconcilePendingRelease(t *testing.T) {
	for _, cargo := range []bool{false, true} {
		t.Run(fmt.Sprintf("cargo=%t", cargo), func(t *testing.T) {
			s, git := repository(t)
			const repo = "org/sdk"
			if cargo {
				for name, text := range map[string]string{
					"Cargo.toml": "[package]\nname=\"sdk\"\nversion = \"1.0.0\"\n",
					"Cargo.lock": "version = 4\n[[package]]\nname = \"sdk\"\nversion = \"1.0.0\"\n",
				} {
					if err := os.WriteFile(filepath.Join(s.Dir, name), []byte(text), 0600); err != nil {
						t.Fatal(err)
					}
				}
				git("add", ".")
				git("commit", "-m", "chore: initialize Cargo")
			}
			git("tag", "v1.0.0")
			git("commit", "--allow-empty", "-m", "feat: original feature")
			git("switch", "-c", "automation/conflux-release")
			original, err := Propose(t.Context(), s.Dir, repo, cargo, true)
			if err != nil {
				t.Fatal(err)
			}
			git("add", ".")
			git("commit", "-m", "chore(release): v1.1.0")
			git("switch", "main")
			git("merge", "--no-ff", "automation/conflux-release", "-m", "Merge pull request #19")
			approved := git("rev-parse", "HEAD")
			releases := []remote{{Tag: "v1.0.0"}}
			headRepo, mergeSHA := repo, approved
			g := GitHub{Token: "fixture", Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				var body string
				switch r.URL.Path {
				case "/repos/org/sdk/releases":
					b, _ := json.Marshal(releases)
					body = string(b)
				case "/repos/org/sdk/commits/" + approved + "/pulls":
					body = fmt.Sprintf(`[{"number":19,"merged_at":"now","merge_commit_sha":%q,"base":{"ref":"main"},"head":{"ref":"automation/conflux-release","repo":{"full_name":%q}}}]`, mergeSHA, headRepo)
				default:
					t.Fatal(r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			plan := func() (Proposal, error) { return g.Reconcile(t.Context(), s.Dir, repo, "main", cargo, true) }
			expectPending := func() {
				t.Helper()
				p, err := plan()
				if err != nil || p.Action != "publish" || p.Commit != approved || p.PR != 19 || p.Tag != "v1.1.0" || p.Notes != original.Notes || git("status", "--porcelain") != "" {
					t.Fatal(p, err)
				}
			}
			expectPending()
			for _, msg := range []string{"feat: later feature", "fix: later fix", "ci: queued run replaced"} {
				git("commit", "--allow-empty", "-m", msg)
			}
			if _, err := Propose(t.Context(), s.Dir, repo, cargo, false); err == nil {
				t.Fatal("expected the original metadata mismatch at the newer tip")
			}
			expectPending()
			headRepo = "fork/sdk"
			if _, err := plan(); err == nil {
				t.Fatal("accepted forked PR")
			}
			headRepo, mergeSHA = repo, git("rev-parse", "HEAD")
			if _, err := plan(); err == nil {
				t.Fatal("accepted unrelated merge")
			}
			mergeSHA = approved
			git("switch", "-c", "unrelated", "v1.0.0")
			git("commit", "--allow-empty", "-m", "unrelated")
			git("tag", "v1.1.0")
			git("switch", "main")
			if _, err := plan(); err == nil {
				t.Fatal("accepted conflicting tag outside main")
			}
			git("tag", "-d", "v1.1.0")
			git("tag", "v1.1.0")
			if _, err := plan(); err == nil {
				t.Fatal("accepted tag pointing to later commit")
			}
			git("tag", "-d", "v1.1.0")
			git("tag", "-a", "v1.1.0", approved, "-m", "approved tag")
			expectPending()
			releases = append(releases, remote{Tag: "v1.1.0", Draft: true})
			expectPending()
			releases[1].Draft = false
			p, err := plan()
			if err != nil || p.Action != "propose" || p.Tag != "v1.2.0" || !strings.Contains(p.Notes, "later feature") || !strings.Contains(p.Notes, "later fix") || strings.Contains(p.Notes, "original feature") {
				t.Fatal(p, err)
			}
		})
	}
}

func TestApprovedPlanRejectsInvalidMetadata(t *testing.T) {
	s, git := repository(t)
	const repo = "org/sdk"
	git("commit", "--allow-empty", "-m", "feat: initial feature")
	if _, err := Propose(t.Context(), s.Dir, repo, false, true); err != nil {
		t.Fatal(err)
	}
	git("add", "CHANGELOG.md")
	git("commit", "-m", "chore(release): v1.0.0")
	approved := git("rev-parse", "HEAD")
	if p, err := approvedPlan(t.Context(), s.Dir, repo, false, "", "", approved, 1); err != nil || p.Tag != "v1.0.0" {
		t.Fatal(p, err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "CHANGELOG.md"), []byte("# Changelog\n\n## [1.0.0](link)\n\nforged notes\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "chore: alter release notes")
	changed := git("rev-parse", "HEAD")
	if _, err := approvedPlan(t.Context(), s.Dir, repo, false, "", "", changed, 2); err == nil {
		t.Fatal("PR identity alone must not authorize invalid release notes")
	}
}
