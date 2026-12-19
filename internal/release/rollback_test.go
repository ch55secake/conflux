package release

import (
	"github.com/ch55secake/conflux/internal/ledger"
	"testing"
)

func TestRollback(t *testing.T) {
	m := ledger.Manifest{Tag: "v1.0.1", Channel: "stable", Repository: "a/b", Assets: map[string]string{"app": "pinned"}, Events: []ledger.Event{{Stage: "verify", State: "ok"}, {Stage: "publish", State: "ok"}}}
	old := m
	old.Tag = "v1.0.0"
	if p, e := Rollback(m, old, false); e != nil || p.Action != "forward_fix_from_prior_source" {
		t.Fatal(p, e)
	}
	if _, e := Rollback(m, old, true); e == nil {
		t.Fatal("implicit downgrade")
	}
	if p, e := Rollback(m, m, true); e != nil || p.Action != "recover_distribution" || m.Assets["app"] != "pinned" {
		t.Fatal(p, e)
	}
}
