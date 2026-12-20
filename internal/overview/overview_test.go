package overview

import (
	"encoding/json"
	"testing"
)

func TestWorkflowDiscovery(t *testing.T) {
	for _, tc := range []struct {
		job  string
		want bool
	}{
		{`uses: ch55secake/conflux/.github/workflows/go.yml@main`, true},
		{`steps: [{uses: ch55secake/conflux@abc}]`, true},
		{`steps: [{run: "bin/conflux stage publish --github"}]`, true},
		{`steps: [{uses: ch55secake/conflux@abc, with: {setup-only: true}}, {run: "conflux recover --only homebrew"}]`, false},
		{`steps: [{run: "conflux --help"}]`, false},
		{`steps: [{run: "# conflux publish"}]`, false},
		{`steps: [{uses: other/conflux@main}]`, false},
	} {
		if usesConflux("jobs:\n  ship:\n    "+tc.job, nil) != tc.want {
			t.Errorf("unexpected discovery for %s", tc.job)
		}
	}
}

func TestReleaseRunAttribution(t *testing.T) {
	const fixture = `{
		"nameWithOwner": "demo/app",
		"head": {"entries":[{"name":"ship.yml","object":{"text":"jobs: {ship: {uses: ch55secake/conflux/.github/workflows/go.yml@v1}}"}}]},
		"defaultBranchRef":{"target":{"checkSuites":{"nodes":[
			{"status":"IN_PROGRESS","workflowRun":{"event":"push","file":{"path":".github/workflows/ship.yml"},"createdAt":"2026-12-20T12:00:00Z","url":"new"}}
		]}}},
		"latestRelease":{"tagName":"v1.0.0","publishedAt":"2026-12-20T11:02:00Z","tagCommit":{
			"file":{"object":{"entries":[
				{"name":"ship.yml","object":{"text":"jobs: {ship: {uses: ./.github/workflows/package.yaml}}"}},
				{"name":"package.yaml","object":{"text":"jobs: {pkg: {steps: [{uses: ch55secake/conflux@abc}]}}"}}
			]}},
			"checkSuites":{"nodes":[
				{"status":"COMPLETED","conclusion":"SUCCESS","workflowRun":{"event":"push","file":{"path":".github/workflows/ship.yml"},"createdAt":"2026-12-20T11:00:00Z","updatedAt":"2026-12-20T11:02:20Z","url":"release"}},
				{"status":"COMPLETED","conclusion":"FAILURE","workflowRun":{"event":"pull_request","file":{"path":".github/workflows/ship.yml"},"createdAt":"2026-12-20T11:01:00Z","updatedAt":"2026-12-20T11:05:00Z"}},
				{"status":"COMPLETED","conclusion":"SUCCESS","workflowRun":{"event":"push","file":{"path":".github/workflows/ship.yml"},"createdAt":"2026-12-20T11:03:00Z","updatedAt":"2026-12-20T11:04:00Z"}}
			]},
			"parents":{"nodes":[{"oid":"parent"}]}
		}}
	}`
	var repo repository
	if err := json.Unmarshal([]byte(fixture), &repo); err != nil {
		t.Fatal(err)
	}
	p, ok := repo.project()
	if !ok || p.Workflow == nil || p.Workflow.URL != "release" || p.Workflow.DurationSeconds != 140 || p.Activity == nil || p.Activity.URL != "new" {
		t.Fatalf("release=%+v activity=%+v", p.Workflow, p.Activity)
	}
	tag := &repo.LatestRelease.TagCommit
	tag.Parents.Nodes[0].CheckSuites = tag.CheckSuites
	tag.CheckSuites = checks{}
	tag.MessageBody = "Release source: unrelated"
	if p, _ := repo.project(); p.Workflow != nil {
		t.Fatal("attributed an unrelated parent run")
	}
	tag.MessageBody = "Release source: parent"
	if p, _ := repo.project(); p.Workflow == nil || p.Workflow.URL != "release" {
		t.Fatal("lost run for a generated release commit")
	}
	tag.File.Object = workflows{}
	if p, ok := repo.project(); !ok || p.Workflow != nil || p.Tag != "v1.0.0" {
		t.Fatal("pre-migration tag should be visible without Conflux timing")
	}
}
