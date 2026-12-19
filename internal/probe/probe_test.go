package probe

import (
	"os"
	"testing"
)

func TestProbe(t *testing.T) {
	d := t.TempDir()
	for _, v := range []string{"old", "new"} {
		if e := os.WriteFile(d+"/"+v, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	sh := func(s string) []string { return []string{"sh", "-ec", s} }
	p := Plan{sh("echo arm64"), sh(`test ! -e app; cp "$ASSET" app`), sh("cat app"), sh(`test "$(cat app)" = old; cp "$ASSET" app`)}
	check := func(arch, v string) error { return p.Check(t.Context(), d+"/new", d+"/old", arch, v) }
	if e := check("arm64", "new"); e != nil {
		t.Fatal(e)
	}
	if check("amd64", "new") == nil || check("arm64", "old") == nil {
		t.Fatal("metadata mismatch ignored")
	}
	p.Upgrade = sh("exit 1")
	if check("arm64", "new") == nil {
		t.Fatal("upgrade failure ignored")
	}
}
