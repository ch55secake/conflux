package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/release"
	"github.com/charmbracelet/x/ansi"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

type result string
type request struct {
	project                          project
	key, title, tag, channel, commit string
	args                             []string
}

func preview(p project, key string) (*request, string) {
	if p.loading || p.snap.Stale || p.snap.Commit == "" || p.report.Action == "blocked" {
		return nil, "Unavailable: refresh release evidence first."
	}
	r := &request{project: p, key: key, tag: p.snap.Tag, channel: "stable", commit: p.snap.Commit}
	config := filepath.Base(p.path)
	dir := filepath.Dir(p.path)
	switch key {
	case "v":
		r.title = "Verify remote bytes"
		r.args = []string{"verify", "--config", config, "--tag", r.tag}
	case "b":
		if p.config.Homebrew.Tap == "" {
			return nil, "No Homebrew distribution configured."
		}
		r.title = "Homebrew-only recovery · preview"
		r.args = []string{"recover", "--only", "homebrew", "--dry-run", "--config", config, "--tag", r.tag}
	case "L":
		if p.report.Distribution == "pending_distribution" {
			return nil, "Finish pending distribution before preparing a release."
		}
		if _, e := os.Stat(filepath.Join(dir, "release.json")); !os.IsNotExist(e) {
			return nil, "Existing release record: recover or archive it first."
		}
		version, e := release.Next(strings.TrimPrefix(p.snap.Tag, "v"), "", "")
		if e != nil {
			return nil, e.Error()
		}
		b, e := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		if e != nil {
			return nil, "No checkout available."
		}
		r.commit = strings.TrimSpace(string(b))
		if r.commit == p.snap.Commit {
			return nil, "This commit is already released."
		}
		r.tag = "v" + version
		r.title = "Local release · tag, build, package, verify"
		r.args = []string{"release", "--config", config, "--version", version, "--apply"}
	case "R":
		m, e := ledger.Read(filepath.Join(dir, "release.json"))
		if e != nil || m.Repository != p.name {
			return nil, "No matching local release.json."
		}
		r.tag = m.Tag
		r.channel = m.Channel
		r.commit = m.Commit
		r.title = "Resume local stages · no publication"
		r.args = []string{"recover", "--config", config, "--tag", m.Tag, "--apply"}
	default:
		return nil, "Unknown action."
	}
	return r, ""
}
func (r request) view(width int) string {
	return brand.Render("Confirm action") + "\n\n" + ansi.Hardwrap(fmt.Sprintf("%s\n%s · %s · %s\n%s\n\nconflux %s", r.title, clean(r.project.name), clean(r.tag), clean(r.channel), clean(r.commit), clean(strings.Join(r.args, " "))), width, true)
}
func (r request) validate(fresh project, allowed bool) error {
	before, after := r.project.snap, fresh.snap
	if !allowed {
		return fmt.Errorf("insufficient repository permissions")
	}
	if fresh.loading || fresh.report.Action == "blocked" || after.Stale || before.Tag != after.Tag || before.Commit != after.Commit || before.TapCommit != after.TapCommit || before.ProposalCommit != after.ProposalCommit || before.PR != after.PR || !maps.Equal(before.AssetIDs, after.AssetIDs) || !maps.Equal(before.Assets, after.Assets) || !reflect.DeepEqual(r.project.config, fresh.config) {
		return fmt.Errorf("release evidence changed; refresh and confirm again")
	}
	next, why := preview(fresh, r.key)
	if next == nil || next.tag != r.tag || next.commit != r.commit || next.channel != r.channel {
		return fmt.Errorf("action no longer current: %s", why)
	}
	return nil
}
func execute(ctx context.Context, r request) string {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	allowed := true
	dir := filepath.Dir(r.project.path)
	if r.key == "L" || r.key == "R" {
		b, e := exec.CommandContext(ctx, "gh", "api", "repos/"+r.project.name, "--jq", ".permissions.push").Output()
		allowed = e == nil && strings.TrimSpace(string(b)) == "true"
		remote, e := exec.CommandContext(ctx, "git", "-C", dir, "remote", "get-url", "origin").Output()
		origin := strings.TrimSuffix(strings.TrimSpace(string(remote)), ".git")
		allowed = allowed && e == nil && (origin == "git@github.com:"+r.project.name || origin == "https://github.com/"+r.project.name)
	}
	if e := r.validate(load(ctx, r.project.path), allowed); e != nil {
		return e.Error()
	}
	bin, e := os.Executable()
	if e != nil {
		return e.Error()
	}
	state, e := os.UserConfigDir()
	if e != nil {
		return e.Error()
	}
	logDir := filepath.Join(state, "conflux")
	if e = os.MkdirAll(logDir, 0700); e != nil {
		return e.Error()
	}
	log, e := os.OpenFile(filepath.Join(logDir, "actions.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e.Error()
	}
	defer func() { _ = log.Close() }()
	record := func(status string) error {
		return json.NewEncoder(log).Encode(map[string]string{"at": time.Now().UTC().Format(time.RFC3339), "repository": r.project.name, "tag": r.tag, "commit": r.commit, "action": r.title, "state": status})
	}
	if e = record("started"); e != nil {
		return e.Error()
	}
	cmd := exec.CommandContext(ctx, bin, r.args...)
	cmd.Dir = dir
	b, e := cmd.CombinedOutput()
	state = "completed"
	if e != nil {
		state = "failed"
	}
	if err := record(state); err != nil {
		return state + "; audit: " + err.Error()
	}
	if len(b) > 1200 {
		b = b[len(b)-1200:]
	}
	return state + ": " + clean(string(b))
}
