package release

import (
	"fmt"
	"github.com/Masterminds/semver/v3"
	"github.com/ch55secake/conflux/internal/ledger"
	"strings"
)

type RollbackPlan struct{ Repository, Channel, From, To, Action string }

// Rollback is advisory; it never moves a tag or writes to distribution.
func Rollback(current, prior ledger.Manifest, distributionOnly bool) (RollbackPlan, error) {
	plan := RollbackPlan{current.Repository, current.Channel, current.Tag, prior.Tag, "blocked"}
	if current.Repository != prior.Repository || current.Channel != prior.Channel {
		return plan, fmt.Errorf("different release streams")
	}
	for _, m := range []ledger.Manifest{current, prior} {
		if !strings.HasPrefix(m.Tag, "v") || Channel(m.Channel, m.Tag[1:]) != nil {
			return plan, fmt.Errorf("invalid channel")
		}
		states := map[string]string{}
		for _, ev := range m.Events {
			states[ev.Stage] = ev.State
		}
		if states["publish"] != "ok" || states["verify"] != "ok" || len(m.Assets) == 0 {
			return plan, fmt.Errorf("missing publication or verification evidence")
		}
	}
	if distributionOnly {
		if current.Tag != prior.Tag || current.Commit != prior.Commit {
			return plan, fmt.Errorf("distribution recovery must use current release")
		}
		plan.Action = "recover_distribution"
		return plan, nil
	}
	a, _ := semver.StrictNewVersion(current.Tag[1:])
	b, _ := semver.StrictNewVersion(prior.Tag[1:])
	if !a.GreaterThan(b) {
		return plan, fmt.Errorf("expected an earlier verified release")
	}
	plan.Action = "review_channel_repin"
	if current.Channel == "stable" {
		plan.Action = "forward_fix_from_prior_source"
	}
	return plan, nil
}
