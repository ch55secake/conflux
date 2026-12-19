package ledger

import (
	"fmt"
	"maps"
	"slices"
)

type Project struct {
	Repository, Tag, Commit, Manifest string
	Requires                          []string
}
type Decision struct{ Repository, Tag, State string }

func Coordinate(projects []Project) ([]Decision, error) {
	index := map[string]Project{}
	for _, p := range projects {
		if p.Repository == "" || p.Tag == "" || !commit.MatchString(p.Commit) || index[p.Repository].Repository != "" {
			return nil, fmt.Errorf("invalid dependency identity %q", p.Repository)
		}
		index[p.Repository] = p
	}
	visiting := map[string]bool{}
	states := map[string]string{}
	order := []Decision{}
	var visit func(string) error
	visit = func(repo string) error {
		if visiting[repo] {
			return fmt.Errorf("cycle at %s", repo)
		}
		if states[repo] != "" {
			return nil
		}
		p, ok := index[repo]
		if !ok {
			return fmt.Errorf("missing dependency %s", repo)
		}
		visiting[repo] = true
		state := "ready"
		for _, dep := range p.Requires {
			if e := visit(dep); e != nil {
				return e
			}
			if states[dep] != "published" {
				state = "blocked"
			}
		}
		if p.Manifest != "" {
			m, e := Read(p.Manifest)
			if e != nil {
				return e
			}
			if m.Repository != repo || m.Tag != p.Tag || m.Commit != p.Commit {
				return fmt.Errorf("dependency pin mismatch: %s", repo)
			}
			events := map[string]string{}
			for _, ev := range m.Events {
				events[ev.Stage] = ev.State
			}
			if events["verify"] == "failed" || events["publish"] == "failed" {
				state = "failed"
			} else if state != "blocked" && events["verify"] == "ok" && events["publish"] == "ok" && len(m.Assets) > 0 {
				state = "published"
			}
		}
		visiting[repo] = false
		states[repo] = state
		order = append(order, Decision{repo, p.Tag, state})
		return nil
	}
	for _, repo := range slices.Sorted(maps.Keys(index)) {
		if e := visit(repo); e != nil {
			return nil, e
		}
	}
	return order, nil
}
