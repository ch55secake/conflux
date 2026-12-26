package release

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/pelletier/go-toml/v2"
)

// Proposal separates a candidate version from a reviewed, publishable one.
type Proposal struct {
	Action string   `json:"action"`
	Base   string   `json:"base"`
	Tag    string   `json:"tag,omitempty"`
	Commit string   `json:"commit,omitempty"`
	PR     int      `json:"pr,omitempty"`
	Notes  string   `json:"notes,omitempty"`
	Files  []string `json:"files,omitempty"`
}

var conventional = regexp.MustCompile(`^([a-z]+)(?:\(([^)]+)\))?(!?): (.+)$`)
var breaking = regexp.MustCompile(`(?m)^BREAKING[ -]CHANGE: (.+)$`)
var heading = regexp.MustCompile(`^## \[(\d+\.\d+\.\d+)\]`)

func changes(log string, preMajor bool) (int, string) {
	var bump int
	var groups [3][]string
	seen := map[string]bool{}
	for _, message := range strings.Split(log, "\x00") {
		subject, body, _ := strings.Cut(strings.TrimSpace(message), "\n")
		m := conventional.FindStringSubmatch(subject)
		if m == nil {
			continue
		}
		level := 0
		switch {
		case m[3] == "!" || breaking.MatchString(body):
			level = 3
		case m[1] == "feat":
			level = 2
		case m[1] == "fix" || m[1] == "perf" || m[1] == "revert" || m[1] == "chore" && m[2] == "deps":
			level = 1
		default:
			continue
		}
		text := m[4]
		if m[2] != "" {
			text = "**" + m[2] + ":** " + text
		}
		if footer := breaking.FindStringSubmatch(body); footer != nil {
			text += " — " + footer[1]
		}
		bump = max(bump, level)
		if !seen[text] {
			groups[level-1] = append(groups[level-1], text)
			seen[text] = true
		}
	}
	if preMajor && bump == 3 {
		bump = 2
	}
	var notes strings.Builder
	for i := len(groups) - 1; i >= 0; i-- {
		if len(groups[i]) != 0 {
			fmt.Fprintf(&notes, "### %s\n\n- %s\n\n", []string{"Fixes and maintenance", "Features", "Breaking changes"}[i], strings.Join(groups[i], "\n- "))
		}
	}
	return bump, strings.TrimSpace(notes.String())
}

func readRegular(dir, name string) (string, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("expected regular file: %s", name)
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

func packageVersion(manifest, lock string) (string, string, error) {
	var cfg struct {
		Package struct{ Name, Version string }
	}
	if err := toml.Unmarshal([]byte(manifest), &cfg); err != nil {
		return "", "", err
	}
	name, v := cfg.Package.Name, cfg.Package.Version
	if name == "" || Channel("stable", v) != nil {
		return "", "", fmt.Errorf("expected a single versioned Cargo package")
	}
	if lock != "" {
		var l struct {
			Package []struct{ Name, Version, Source string }
		}
		if err := toml.Unmarshal([]byte(lock), &l); err != nil {
			return "", "", err
		}
		found := 0
		for _, p := range l.Package {
			if p.Source == "" && p.Name == name && p.Version == v {
				found++
			}
		}
		if found != 1 {
			return "", "", fmt.Errorf("lock mismatch for %s", name)
		}
	}
	return name, v, nil
}

// Propose considers actual commits, not GitHub's synthesized merge messages.
// A release PR is recognized by its complete changelog entry and package
// metadata, independently of whether GitHub merged, rebased or squashed it.
func Propose(ctx context.Context, dir, repo string, cargo, write bool) (Proposal, error) {
	return propose(ctx, dir, repo, cargo, write, "")
}

// Only reconciliation may exclude a tag, after verifying that it pins the
// approved merge and has no published release. Recompute the original plan.
func propose(ctx context.Context, dir, repo string, cargo, write bool, omit string) (Proposal, error) {
	p := Proposal{Action: "none"}
	if !regexp.MustCompile(`^[\w.-]+/[\w.-]+$`).MatchString(repo) {
		return p, fmt.Errorf("expected owner/repository")
	}
	shallow, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-shallow-repository").Output()
	if err != nil || strings.TrimSpace(string(shallow)) != "false" {
		return p, fmt.Errorf("release proposals require a full Git checkout with tags")
	}
	base, err := Baseline(ctx, dir, "", omit)
	if err != nil {
		return p, err
	}
	span := "HEAD"
	if base != "" {
		p.Base = "v" + base
		span = "refs/tags/" + p.Base + "..HEAD"
	}
	log, err := exec.CommandContext(ctx, "git", "-C", dir, "log", "--no-merges", "-z", "--format=%B", span, "--").Output()
	if err != nil {
		return p, err
	}
	bump, notes := changes(string(log), strings.HasPrefix(base, "0."))
	if bump == 0 {
		return p, nil
	}

	var name, current, manifest, lock string
	if cargo {
		if manifest, err = readRegular(dir, "Cargo.toml"); err != nil {
			return p, err
		}
		if lock, err = readRegular(dir, "Cargo.lock"); err != nil {
			return p, err
		}
		if name, current, err = packageVersion(manifest, lock); err != nil {
			return p, err
		}
	}
	target := "1.0.0"
	if base != "" {
		prev, err := semver.StrictNewVersion(base)
		if err != nil {
			return p, err
		}
		switch bump {
		case 3:
			target = prev.IncMajor().String()
		case 2:
			target = prev.IncMinor().String()
		default:
			target = prev.IncPatch().String()
		}
	} else if cargo {
		target = current
	}
	p.Tag = "v" + target
	link := "https://github.com/" + repo + "/releases/tag/" + p.Tag
	if base != "" {
		link = "https://github.com/" + repo + "/compare/" + p.Base + "..." + p.Tag
	}
	p.Notes = fmt.Sprintf("## [%s](%s)\n\n%s", target, link, notes)
	changelog, err := readRegular(dir, "CHANGELOG.md")
	if err != nil {
		return p, err
	}
	history := strings.TrimSpace(strings.TrimPrefix(changelog, "# Changelog"))
	first := heading.FindStringSubmatch(history)
	if first != nil && first[1] == target {
		entry, _, _ := strings.Cut(history, "\n## ")
		if strings.TrimSpace(entry) != p.Notes || cargo && current != target {
			return p, fmt.Errorf("release metadata disagrees with %s; refresh the proposal", p.Tag)
		}
		if err := (Source{Dir: dir, Commit: "HEAD"}).Clean(ctx); err != nil {
			return p, err
		}
		if err := exec.CommandContext(ctx, "git", "-C", dir, "ls-files", "--error-unmatch", "CHANGELOG.md").Run(); err != nil {
			return p, fmt.Errorf("commit the proposed changelog before publishing")
		}
		p.Action = "publish"
		return p, nil
	}
	if first != nil && first[1] != base {
		return p, fmt.Errorf("unpublished changelog entry %s; recover it before proposing another version", first[1])
	}
	p.Action = "propose"
	p.Files = []string{"CHANGELOG.md"}
	edits := map[string]string{"CHANGELOG.md": strings.TrimSpace("# Changelog\n\n"+p.Notes+"\n\n"+history) + "\n"}
	if cargo && base != "" {
		if current != base {
			return p, fmt.Errorf("Cargo version %s disagrees with %s", current, p.Base)
		}
		manifest, lock, err = editCargo(manifest, lock, "package", base, target, []string{name})
		if err != nil {
			return p, err
		}
		p.Files = append(p.Files, "Cargo.toml")
		edits["Cargo.toml"] = manifest
		if lock != "" {
			p.Files = append(p.Files, "Cargo.lock")
			edits["Cargo.lock"] = lock
		}
	}
	if write {
		for _, f := range p.Files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(edits[f]), 0644); err != nil {
				return p, err
			}
		}
	}
	return p, nil
}
