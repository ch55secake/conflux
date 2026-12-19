package observe

import (
	"os"
	"strings"
	"testing"
)

func TestTaggedLayouts(t *testing.T) {
	f, e := os.Open("../../examples/caelum/conflux.toml")
	if e != nil {
		t.Fatal(e)
	}
	c, e := Load(f)
	_ = f.Close()
	if e != nil {
		t.Fatal(e)
	}
	for _, modern := range []bool{true, false} {
		g := Reader(func(path, _ string) ([]byte, error) {
			if strings.Contains(path, "trees") {
				if !modern {
					return []byte(`{"tree":[{"path":"Cargo.toml"}]}`), nil
				}
				return []byte(`{"tree":[{"path":"scripts/release/asset-layout.json"},{"path":"scripts/release/macos-architectures.json"}]}`), nil
			}
			if strings.Contains(path, "architectures") {
				return []byte(`["aarch64"]`), nil
			}
			return []byte(`{"version":1,"linux_desktop":true}`), nil
		})
		names, e := g.layout(c, "abc", "v1.0.0")
		if e != nil || len(names) != 4 || (names["Caelum-v1.0.0-x86_64.AppImage"] != "") != modern || (names["Caelum-v1.0.0-x86_64.dmg"] != "") == modern {
			t.Fatal(names, e)
		}
	}
	d := strings.Repeat("a", 64)
	p, e := c.parseFormula([]byte("url \"https://github.com/caelurium/caelum/releases/download/v1.0.0/caelum-cli-v1.0.0-aarch64-apple-darwin.tar.gz\"\nsha256 \"" + d + "\""))
	if e != nil {
		t.Fatal(e)
	}
	p, e = c.addCask(p, "  version \"1.0.0\"\n  sha256 \""+d+"\"\n  url \"https://github.com/caelurium/caelum/releases/download/v#{version}/Caelum-v#{version}-aarch64.dmg\"")
	if e != nil || len(p.Pins) != 2 {
		t.Fatal(p, e)
	}
}
