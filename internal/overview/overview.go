// Package overview discovers Conflux projects without checking out or running
// repository code. Release metadata is separate from artifact verification.
package overview

import (
	"regexp"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

type Project struct {
	Deployment     *Deployment `json:",omitempty"`
	Repository     string
	Tag            string    `json:",omitempty"`
	PublishedAt    time.Time `json:",omitzero"`
	Commit         string    `json:",omitempty"`
	ReleaseURL     string    `json:",omitempty"`
	TagHasWorkflow bool      `json:",omitempty"`
	Workflow       *Run      `json:",omitempty"`
	Activity       *Run      `json:",omitempty"`
}

type Run struct {
	URL, State      string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DurationSeconds int64 `json:",omitempty"`
}

type workflows struct {
	Entries []struct {
		Name   string
		Object struct{ Text string }
	}
}

type checks struct {
	Nodes []struct {
		Status, Conclusion string
		WorkflowRun        *struct {
			File      struct{ Path string }
			Event     string
			URL       string
			CreatedAt time.Time
			UpdatedAt time.Time
		}
	}
}

type repository struct {
	NameWithOwner    string
	Config           struct{ Text string }
	Deployment       struct{ Text string }
	Head             workflows
	DefaultBranchRef struct {
		Name   string
		Target struct{ CheckSuites checks }
	}
	LatestRelease struct {
		TagName, URL string
		PublishedAt  time.Time
		TagCommit    struct {
			OID         string
			File        struct{ Object workflows }
			CheckSuites checks
			MessageBody string
			Parents     struct {
				Nodes []struct {
					OID         string
					CheckSuites checks
				}
			}
		}
	}
}

var cli = regexp.MustCompile(`(?:^|[\s;&|(])(?:[^\s;|&]*/)?conflux["']?\s+(?:release|propose|publish|stage\s+publish)(?:\s|$)`)

// Look at executable steps, not workflow names, comments, or references to
// the CLI in a tap's install tests.
func usesConflux(text string, local map[string]bool) bool {
	if !strings.Contains(strings.ToLower(text), "conflux") && !strings.Contains(text, "./.github/workflows/") {
		return false
	}
	var workflow struct {
		Jobs map[string]struct {
			Uses  string
			Steps []struct {
				Uses, Run string
				With      struct {
					SetupOnly string `yaml:"setup-only"`
				}
			}
		}
	}
	if yaml.Unmarshal([]byte(text), &workflow) != nil {
		return false
	}
	for _, job := range workflow.Jobs {
		if strings.HasPrefix(strings.ToLower(job.Uses), "ch55secake/conflux/.github/workflows/") || local[strings.TrimPrefix(job.Uses, "./")] {
			return true
		}
		for _, step := range job.Steps {
			if strings.HasPrefix(strings.ToLower(step.Uses), "ch55secake/conflux@") && step.With.SetupOnly != "true" {
				return true
			}
			for line := range strings.SplitSeq(step.Run, "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "#") && cli.MatchString(line) {
					return true
				}
			}
		}
	}
	return false
}

func (w workflows) paths() map[string]bool {
	paths := make(map[string]bool)
	// A release workflow may delegate publication to another local workflow.
	for {
		before := len(paths)
		for _, file := range w.Entries {
			path := ".github/workflows/" + file.Name
			if !paths[path] && (strings.HasSuffix(file.Name, ".yml") || strings.HasSuffix(file.Name, ".yaml")) && usesConflux(file.Object.Text, paths) {
				paths[path] = true
			}
		}
		if len(paths) == before {
			return paths
		}
	}
}

func (repo repository) project() (Project, bool) {
	head := repo.Head.paths()
	if len(head) == 0 {
		var config struct{ Repository string }
		if toml.Unmarshal([]byte(repo.Config.Text), &config) != nil || !strings.EqualFold(config.Repository, repo.NameWithOwner) {
			return Project{}, false
		}
	}
	r := repo.LatestRelease
	p := Project{Repository: repo.NameWithOwner, Tag: r.TagName, PublishedAt: r.PublishedAt, ReleaseURL: r.URL, Commit: r.TagCommit.OID}
	tagPaths := r.TagCommit.File.Object.paths()
	p.TagHasWorkflow = len(tagPaths) != 0
	p.Workflow = r.TagCommit.CheckSuites.match(tagPaths, r.PublishedAt, true)
	// Some publishers generate a version commit after the run starts. Only
	// follow its release-source trailer when it names the actual parent.
	if p.Workflow == nil && len(r.TagCommit.Parents.Nodes) != 0 {
		parent := r.TagCommit.Parents.Nodes[0]
		if parent.OID != "" && strings.TrimSpace(r.TagCommit.MessageBody) == "Release source: "+parent.OID {
			p.Workflow = parent.CheckSuites.match(tagPaths, r.PublishedAt, true)
		}
	}
	p.Activity = repo.DefaultBranchRef.Target.CheckSuites.match(head, r.PublishedAt, false)
	return p, true
}

// For a release, only associate a run on the tagged commit whose workflow
// used Conflux then and whose lifetime contains publication. For HEAD, show
// new work separately so a failed attempt never replaces a published tag.
func (c checks) match(paths map[string]bool, published time.Time, release bool) *Run {
	var latest *Run
	for _, suite := range c.Nodes {
		run := suite.WorkflowRun
		if run == nil || !paths[run.File.Path] || strings.HasPrefix(run.Event, "pull_request") || run.CreatedAt.IsZero() {
			continue
		}
		if release {
			if run.CreatedAt.After(published) || run.UpdatedAt.Before(published) {
				continue
			}
		} else if !run.CreatedAt.After(published) {
			continue
		}
		if latest != nil && !run.CreatedAt.After(latest.CreatedAt) {
			continue
		}
		state := suite.Conclusion
		if state == "" {
			state = suite.Status
		}
		latest = &Run{URL: run.URL, State: strings.ToLower(state), CreatedAt: run.CreatedAt, UpdatedAt: run.UpdatedAt}
		if suite.Status == "COMPLETED" && !run.UpdatedAt.Before(run.CreatedAt) {
			latest.DurationSeconds = int64(run.UpdatedAt.Sub(run.CreatedAt).Seconds())
		}
	}
	return latest
}
