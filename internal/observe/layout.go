package observe

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

func (c Config) addCask(p Package, src string) (Package, error) {
	fields := regexp.MustCompile(`(?m)^  version "([0-9.]+)"\s+sha256 "([a-f0-9]{64})"`).FindStringSubmatch(src)
	url := "https://github.com/" + c.Repository + "/releases/download/v#{version}/" + strings.ReplaceAll(c.Artifacts.Files["desktop"], "{version}", "#{version}")
	if fields == nil || !stable.MatchString("v"+fields[1]) || !strings.Contains(src, `url "`+url+`"`) {
		return Package{}, fmt.Errorf("unsupported cask")
	}
	tag := "v" + fields[1]
	if p.Tag != "" && p.Tag != tag {
		return Package{}, fmt.Errorf("linked versions disagree")
	}
	if p.Pins == nil {
		p.Pins = map[string]string{}
	}
	p.Tag = tag
	p.Pins["desktop"] = fields[2]
	return p, nil
}
func (g Reader) layout(c Config, sha, tag string) (map[string]string, error) {
	if c.Artifacts.Layout != "caelum" {
		return nil, fmt.Errorf("unknown tagged layout")
	}
	var tree struct {
		Truncated bool
		Tree      []struct{ Path string }
	}
	if e := g.read(c.Repository+"/git/trees/"+sha+"?recursive=1", &tree); e != nil {
		return nil, e
	}
	if tree.Truncated || len(tree.Tree) == 0 {
		return nil, fmt.Errorf("incomplete tagged tree")
	}
	linux, armOnly := false, false
	for _, file := range tree.Tree {
		if file.Path != "scripts/release/asset-layout.json" && file.Path != "scripts/release/macos-architectures.json" {
			continue
		}
		b, e := g(c.Repository+"/contents/"+file.Path+"?ref="+sha, "application/vnd.github.raw+json")
		if e != nil {
			return nil, e
		}
		if strings.HasSuffix(file.Path, "asset-layout.json") {
			var v struct {
				Version int
				Linux   bool `json:"linux_desktop"`
			}
			if json.Unmarshal(b, &v) != nil || v.Version != 1 || !v.Linux {
				return nil, fmt.Errorf("unsupported Linux layout")
			}
			linux = true
		} else {
			var arches []string
			if json.Unmarshal(b, &arches) != nil || len(arches) != 1 || arches[0] != "aarch64" {
				return nil, fmt.Errorf("unsupported macOS layout")
			}
			armOnly = true
		}
	}
	names := c.Names(tag)
	for n, role := range names {
		if strings.HasSuffix(n, ".AppImage") {
			if !linux {
				delete(names, n)
			}
			continue
		}
		if !armOnly {
			names[strings.Replace(n, "aarch64", "x86_64", 1)] = "intel-" + role
		}
	}
	return names, nil
}
