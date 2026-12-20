package overview

import (
	"strings"
	"testing"
	"time"
)

func TestDeploymentEvidence(t *testing.T) {
	d := Deployment{Environment: "production"}
	sha := strings.Repeat("a", 40)
	w := workflowRun{Title: "Conflux production apply", Event: "push", Status: "completed", Conclusion: "success", SHA: sha, Created: time.Unix(10, 0), Updated: time.Unix(60, 0)}
	d.observe(w)
	w.Title = "conflux-production-apply"
	w.SHA = strings.Repeat("b", 40)
	w.Created, w.Updated = time.Unix(70, 0), time.Unix(80, 0)
	w.Conclusion = "failure"
	d.observe(w)
	w.Conclusion = "success"
	w.Event = "pull_request"
	d.observe(w)
	w.Event = "workflow_dispatch"
	w.Title = "conflux-production-plan"
	d.observe(w)
	w.Title = "conflux-production-drift"
	d.observe(w)
	if d.Revision != sha || d.Applied.DurationSeconds != 50 || d.Attempt.State != "failure" || d.Drift.State != "success" {
		t.Fatalf("mixed deployment evidence: %+v", d)
	}
}
