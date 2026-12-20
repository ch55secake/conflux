package overview

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type Deployment struct {
	Environment, Application, Published, Version, Digest, Revision string
	Applied, Attempt, Drift                                        *Run
}

type workflowRun struct {
	Title                     string `json:"display_title"`
	Event, Status, Conclusion string
	SHA                       string    `json:"head_sha"`
	URL                       string    `json:"html_url"`
	Created                   time.Time `json:"created_at"`
	Updated                   time.Time `json:"updated_at"`
}

var revision = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (d *Deployment) observe(w workflowRun) {
	if !revision.MatchString(w.SHA) || w.Created.IsZero() {
		return
	}
	r := &Run{URL: w.URL, CreatedAt: w.Created, UpdatedAt: w.Updated, State: w.Status}
	if w.Status == "completed" {
		r.State = w.Conclusion
		r.DurationSeconds = int64(w.Updated.Sub(w.Created).Seconds())
	}
	switch w.Title {
	case "conflux-" + d.Environment + "-apply", "Conflux " + d.Environment + " apply":
		if w.Event != "push" && w.Event != "workflow_dispatch" {
			return
		}
		if d.Attempt == nil || w.Created.After(d.Attempt.CreatedAt) {
			d.Attempt = r
		}
		if r.State == "success" && (d.Applied == nil || w.Updated.After(d.Applied.UpdatedAt)) {
			d.Applied = r
			d.Revision = w.SHA
		}
	case "conflux-" + d.Environment + "-drift", "Conflux " + d.Environment + " drift":
		if (w.Event == "schedule" || w.Event == "workflow_dispatch") && (d.Drift == nil || w.Created.After(d.Drift.CreatedAt)) {
			d.Drift = r
		}
	}
}

func (repo repository) deployment(ctx context.Context) (*Deployment, error) {
	var config struct{ Environment, Application, Workflow, Pin string }
	safe := regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_./-]*$`)
	if err := toml.Unmarshal([]byte(repo.Deployment.Text), &config); err != nil ||
		!safe.MatchString(config.Environment) || !safe.MatchString(config.Application) ||
		!safe.MatchString(config.Workflow) || path.Base(config.Workflow) != config.Workflow ||
		!safe.MatchString(config.Pin) || path.Clean(config.Pin) != config.Pin {
		return nil, fmt.Errorf("invalid conflux-deployment.toml")
	}
	d := &Deployment{Environment: config.Environment, Application: config.Application}
	root := "repos/" + repo.NameWithOwner
	b, err := gh(ctx, root+"/actions/workflows/"+config.Workflow+"/runs?per_page=100&branch="+url.QueryEscape(repo.DefaultBranchRef.Name))
	if err != nil {
		return nil, err
	}
	var result struct {
		Runs []workflowRun `json:"workflow_runs"`
	}
	if err = json.Unmarshal(b, &result); err != nil {
		return nil, err
	}
	for _, w := range result.Runs {
		d.observe(w)
	}
	if d.Applied == nil {
		return d, nil
	}
	b, err = gh(ctx, root+"/contents/"+config.Pin+"?ref="+d.Revision, "-H", "Accept: application/vnd.github.raw+json")
	if err != nil {
		return nil, err
	}
	var pin struct{ Version, Digest string }
	if json.Unmarshal(b, &pin) != nil || !regexp.MustCompile(`^(bootstrap|v\d+\.\d+\.\d+)$`).MatchString(pin.Version) || !regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(pin.Digest) {
		return nil, fmt.Errorf("invalid image pin at %s", d.Revision)
	}
	d.Version, d.Digest = pin.Version, pin.Digest
	return d, nil
}
