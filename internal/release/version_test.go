package release

import (
	"strings"
	"testing"
)

func TestPolicies(t *testing.T) {
	for _, tc := range [][4]string{{"", "", "", "1.0.0"}, {"1.0.9", "", "1.0.9", "1.0.10"}, {"1.0.9", "", "1.1.0", "1.1.0"}, {"1.0.9", "2.0.0-beta.1", "", "2.0.0-beta.1"}, {"1.0.9", "1.0.8", "", ""}, {"1.0.9", "1.01.0", "", ""}, {"1.0.9", "1.0.9+repair", "", ""}} {
		v, e := Next(tc[0], tc[1], tc[2])
		if v != tc[3] || (e != nil) != (v == "") {
			t.Fatal(tc, v, e)
		}
	}
	if Notes("v1", []string{"fix: one\nbody", "chore(release): v1"}) != "## v1\n\n- fix: one\n" {
		t.Fatal("notes")
	}
}
func TestCargo(t *testing.T) {
	m := "[workspace.package]\nversion = \"1.0.0\"\n"
	l := "version = 4\n[[package]]\nname = \"cli\"\nversion = \"1.0.0\"\n"
	external := "[[package]]\nname = \"other\"\nversion = \"1.0.0\"\nsource = \"registry\"\n"
	a, b, e := Cargo(m, l+external, "1.0.1", []string{"cli"})
	if e != nil || !strings.Contains(a, "1.0.1") || !strings.Contains(b, "1.0.1") || !strings.HasSuffix(b, external) {
		t.Fatal(a, b, e)
	}
	if _, _, e = Cargo(m, external, "1.0.1", []string{"cli"}); e == nil {
		t.Fatal("missing member")
	}
}
