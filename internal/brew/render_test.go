package brew

import (
	"fmt"
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	d := strings.Repeat("f", 64)
	formula := func(name string, urls ...string) Recipe {
		r := Recipe{Path: "Formula/n/" + name + ".rb", Current: "1.0.0"}
		for i, u := range urls {
			r.Pins = append(r.Pins, Pin{u, fmt.Sprintf("%064x", i)})
			r.Source += `url "` + strings.ReplaceAll(u, "{version}", r.Current) + "\"\n  sha256 \"" + d + "\"\n"
		}
		r.Source += "custom_install\n"
		return r
	}
	nova := formula("nova", "v{version}/linux-amd64", "v{version}/linux-arm64", "v{version}/darwin-amd64", "v{version}/darwin-arm64", "v{version}/boat.py")
	for _, v := range []string{"1.0.0", "1.0.1"} {
		out, e := Render(v, nova)
		if e != nil {
			t.Fatal(e)
		}
		expected := ""
		for i, n := range []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64", "boat.py"} {
			expected += fmt.Sprintf("url \"v%s/%s\"\n  sha256 \"%064x\"\n", v, n, i)
		}
		if out[nova.Path] != expected+"custom_install\n" {
			t.Fatal(out)
		}
	}
	for _, app := range []string{"Helios", "Caelum"} {
		url := app + "-v{version}-aarch64.dmg"
		tmpl := "  version \"%s\"\n  sha256 \"%s\"\n  url \"" + app + "-v#{version}-aarch64.dmg\"\n  app \"" + app + ".app\"\n"
		c := Recipe{"Casks/" + strings.ToLower(app) + ".rb", fmt.Sprintf(tmpl, "1.0.0", d), "1.0.0", []Pin{{url, strings.Repeat("a", 64)}}}
		recipes := []Recipe{c}
		if app == "Caelum" {
			recipes = append(recipes, formula("caelum-cli", "caelum-cli-v{version}.tar.gz"))
		}
		out, e := Render("1.1.0", recipes...)
		if e != nil || len(out) != len(recipes) || out[c.Path] != fmt.Sprintf(tmpl, "1.1.0", strings.Repeat("a", 64)) {
			t.Fatal(out, e)
		}
		recipes[len(recipes)-1].Current = "1.2.0"
		if partial, e := Render("1.1.0", recipes...); partial != nil || e == nil {
			t.Fatal("downgrade")
		}
	}
}
