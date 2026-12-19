package brew

import (
	"context"
	"fmt"
	"testing"
)

func TestLinkedGate(t *testing.T) {
	packages := []Package{{"caelum-cli", "Formula/c/caelum-cli.rb", []string{"caelum", "--version"}, "caelum 1.0.0"}, {"caelum", "Casks/caelum.rb", nil, "caelum 1.0.0"}}
	for fail := 0; fail <= 10; fail++ {
		calls := 0
		run := func(_ context.Context, args ...string) (string, error) {
			calls++
			if calls == fail {
				return "", fmt.Errorf("failed")
			}
			if args[0] == "caelum" || args[1] == "list" {
				if fail == 10 {
					return "old", nil
				}
				return "caelum 1.0.0\n", nil
			}
			return "", nil
		}
		err := Gate(t.Context(), run, packages...)
		if (err == nil) != (fail == 0) || fail == 0 && calls != 9 || fail > 0 && fail < 10 && calls != fail {
			t.Fatal(fail, calls, err)
		}
	}
}
