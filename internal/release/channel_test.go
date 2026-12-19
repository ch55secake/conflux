package release

import (
	"crypto/sha256"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPromotion(t *testing.T) {
	for _, ch := range []string{"beta", "development", "canary", "nightly"} {
		v := "1.0.0-" + ch + ".1"
		if Channel(ch, v) != nil || Channel("stable", v) == nil {
			t.Fatal(ch)
		}
	}
	dir := t.TempDir()
	if e := os.WriteFile(dir+"/app", nil, 0600); e != nil {
		t.Fatal(e)
	}
	m := ledger.Manifest{Schema: 1, Repository: "a/b", Builder: "local", Tag: "v1.0.0-beta.1", Channel: "beta", Commit: strings.Repeat("a", 40), Assets: map[string]string{"app": fmt.Sprintf("%x", sha256.Sum256(nil))}, Events: []ledger.Event{{Stage: "verify", State: "ok", At: time.Now()}}}
	for _, n := range []string{"app", "app-1.0.0"} {
		next, e := Promote(m, dir, "stable", "v1.0.0", []string{n}, true)
		if e != nil || (len(next.Assets) > 0) != (n == "app") || m.Channel != "beta" {
			t.Fatal(next, e)
		}
	}
}
