// Package brew prepares Homebrew file changes without evaluating Ruby.
package brew

import (
	"fmt"
	"go/version"
	"regexp"
	"strings"
)

// Pin identifies a literal formula URL or interpolated cask URL.
// {version} is the unprefixed semantic version.
type Pin struct{ URL, Digest string }
type Recipe struct {
	Path, Source, Current string
	Pins                  []Pin
}

var semver = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
var hash = regexp.MustCompile(`^[0-9a-f]{64}$`)
var revision = regexp.MustCompile(`(?m)^  revision \d+\n`)

// Render returns a complete linked set or no changes on failure.
func Render(target string, recipes ...Recipe) (map[string]string, error) {
	if !semver.MatchString(target) || len(recipes) == 0 {
		return nil, fmt.Errorf("invalid package set")
	}
	files := map[string]string{}
	for _, r := range recipes {
		if !semver.MatchString(r.Current) || version.Compare("go"+r.Current, "go"+target) > 0 || len(r.Pins) == 0 || files[r.Path] != "" {
			return nil, fmt.Errorf("invalid or newer package: %s", r.Path)
		}
		src := r.Source
		switch {
		case strings.HasPrefix(r.Path, "Casks/"):
			p := r.Pins[0]
			old := `version "` + r.Current + `"`
			sha := regexp.MustCompile(`(?m)^  sha256 "[a-f0-9]{64}"$`)
			if len(r.Pins) != 1 || !hash.MatchString(p.Digest) || strings.Count(src, old) != 1 || len(sha.FindAllString(src, -1)) != 1 || !strings.Contains(src, `url "`+strings.ReplaceAll(p.URL, "{version}", "#{version}")+`"`) {
				return nil, fmt.Errorf("unsupported cask %s", r.Path)
			}
			src = strings.Replace(src, old, `version "`+target+`"`, 1)
			src = sha.ReplaceAllString(src, `  sha256 "`+p.Digest+`"`)
		case strings.HasPrefix(r.Path, "Formula/"):
			seen := map[string]bool{}
			if strings.Count(src, `sha256 "`) != len(r.Pins) {
				return nil, fmt.Errorf("pin count mismatch")
			}
			for _, p := range r.Pins {
				old := strings.ReplaceAll(p.URL, "{version}", r.Current)
				if !hash.MatchString(p.Digest) || seen[old] || old == p.URL {
					return nil, fmt.Errorf("invalid pin %s", p.URL)
				}
				seen[old] = true
				pattern := regexp.MustCompile(`url "` + regexp.QuoteMeta(old) + `"(\s+)sha256 "[0-9a-f]{64}"`)
				match := pattern.FindAllStringSubmatch(src, -1)
				if len(match) != 1 {
					return nil, fmt.Errorf("unmatched pin %s", old)
				}
				src = strings.Replace(src, match[0][0], `url "`+strings.ReplaceAll(p.URL, "{version}", target)+`"`+match[0][1]+`sha256 "`+p.Digest+`"`, 1)
			}
			if target != r.Current {
				src = revision.ReplaceAllString(src, "")
			}
		default:
			return nil, fmt.Errorf("unsupported package path %s", r.Path)
		}
		files[r.Path] = src
	}
	return files, nil
}
