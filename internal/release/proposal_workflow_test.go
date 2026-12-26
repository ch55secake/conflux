package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Exercise the actual Actions step with a Git remote and a failed first
// publication. Stub the API and CLI boundaries; Reconcile's metadata and
// provenance checks are exercised against real history in reconcile_test.go.
func TestProposalWorkflowRecovery(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("workflow requires jq")
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct{ ID, Run string }
		}
	}
	data, err := os.ReadFile("../../.github/workflows/propose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	var script string
	for _, step := range workflow.Jobs["proposal"].Steps {
		if step.ID == "plan" {
			script = step.Run
		}
	}
	s, git := repository(t)
	git("commit", "--allow-empty", "-m", "chore(release): v1.1.0")
	approved := git("rev-parse", "HEAD")
	git("commit", "--allow-empty", "-m", "feat: later")
	tip := git("rev-parse", "HEAD")
	origin := t.TempDir()
	git("init", "--bare", origin)
	git("remote", "add", "origin", origin)
	git("push", "origin", "main")
	const fixture = `
gh() {
  case "$*" in
    *git/refs*)
      for arg in "$@"; do
        case "$arg" in ref=*) ref=${arg#ref=};; sha=*) sha=${arg#sha=};; esac
      done
      git push origin "$sha:$ref" || return 1
      # Simulate losing the create race to an identical writer.
      return 1 ;;
    */commits/main*) git rev-parse HEAD ;;
    *pulls\?*) return 0 ;;
    *) return 2 ;;
  esac
}
conflux() {
  case "$1" in
    propose)
      if [[ -f published ]]; then
        echo '{"action":"propose","tag":"v1.2.0","base":"v1.1.0","files":["CHANGELOG.md"],"notes":"later"}'
      else
        echo '{"action":"publish","pr":19,"tag":"v1.1.0","commit":"'"$APPROVED"'"}'
      fi ;;
    publish)
      [[ "$*" == *"--source-only --tag v1.1.0 --commit $APPROVED --apply" ]]
      [[ "$(git rev-parse refs/tags/v1.1.0)" == "$APPROVED" ]]
      [[ "$FAIL" == false && ! -f published ]]
      touch published ;;
    *) return 2 ;;
  esac
}
`
	run := func(mode, event string, fail, wantSuccess bool) string {
		t.Helper()
		out := filepath.Join(t.TempDir(), "output")
		cmd := exec.Command("bash", "-c", fixture+script)
		cmd.Dir = s.Dir
		cmd.Env = append(os.Environ(), "GITHUB_REPOSITORY=org/sdk", "GITHUB_REF_NAME=main", "GITHUB_SHA="+event,
			"PUBLICATION="+mode, "GITHUB_OUTPUT="+out, "RUNNER_TEMP="+t.TempDir(), "CARGO_PACKAGE=false",
			"APPROVED="+approved, "FAIL="+strconv.FormatBool(fail))
		log, err := cmd.CombinedOutput()
		if (err == nil) != wantSuccess {
			t.Fatalf("%s: %v\n%s", mode, err, log)
		}
		result, _ := os.ReadFile(out)
		return string(result)
	}
	if out := run("event", tip, false, false); out != "" {
		t.Fatal("legacy publisher received an unsafe tag", out)
	}
	if out := run("source", approved, true, false); out != "" || git("rev-parse", "v1.1.0") != approved {
		t.Fatal("failed publication advanced or lost its tag", out)
	}
	want := "approved=v1.1.0\ncommit=" + approved + "\n"
	if out := run("handoff", tip, false, true); out != want {
		t.Fatal(out)
	}
	run("resume", tip, false, false)
	if out := run("source", tip, false, true); !strings.Contains(out, want) || !strings.Contains(out, "candidate=v1.2.0") {
		t.Fatal("replacement run did not publish and resume", out)
	}
	if out := run("source", tip, false, true); strings.Contains(out, "approved=") || !strings.Contains(out, "candidate=v1.2.0") {
		t.Fatal("duplicate run", out)
	}
}
