package release

import (
	"fmt"
	"github.com/Masterminds/semver/v3"
	"github.com/pelletier/go-toml/v2"
	"regexp"
	"strings"
)

// Next accepts bare versions. Empty latest denotes the first release.
func Next(latest, explicit, workspace string) (string, error) {
	var prev *semver.Version
	var e error
	if latest != "" {
		prev, e = semver.StrictNewVersion(latest)
		if e != nil {
			return "", e
		}
	}
	desired := explicit
	if workspace != "" && workspace != latest {
		if explicit != "" && explicit != workspace {
			return "", fmt.Errorf("workspace disagrees with override")
		}
		desired = workspace
	}
	if desired == "" {
		if prev == nil {
			return "1.0.0", nil
		}
		if prev.Prerelease() != "" {
			return "", fmt.Errorf("explicit version required after prerelease")
		}
		desired = prev.IncPatch().String()
	}
	v, e := semver.StrictNewVersion(desired)
	if e != nil || prev != nil && !v.GreaterThan(prev) {
		return "", fmt.Errorf("version %q must advance %q", desired, latest)
	}
	return desired, nil
}

func Notes(tag string, subjects []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n", tag)
	for _, s := range subjects {
		subject, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
		if subject != "" && !strings.HasPrefix(subject, "chore(release):") {
			fmt.Fprintf(&b, "\n- %s", subject)
		}
	}
	return b.String() + "\n"
}

// Cargo returns both edits together. Only explicitly selected local packages
// inheriting workspace.package.version may change.
func Cargo(manifest, lock, target string, members []string) (string, string, error) {
	var cfg struct {
		Workspace struct{ Package struct{ Version string } }
	}
	if e := toml.Unmarshal([]byte(manifest), &cfg); e != nil {
		return "", "", e
	}
	old := cfg.Workspace.Package.Version
	return editCargo(manifest, lock, "workspace.package", old, target, members)
}

func editCargo(manifest, lock, sectionName, old, target string, members []string) (string, string, error) {
	if _, e := Next(old, target, ""); e != nil || old == "" || target == "" || len(members) == 0 {
		return "", "", fmt.Errorf("invalid Cargo transition")
	}
	field := regexp.MustCompile(`(?m)^version\s*=\s*"` + regexp.QuoteMeta(old) + `"`)
	section := regexp.MustCompile(`(?m)^\[` + regexp.QuoteMeta(sectionName) + `\]\s*$`).FindStringIndex(manifest)
	if section == nil {
		return "", "", fmt.Errorf("%s version missing", sectionName)
	}
	tail := manifest[section[1]:]
	body, _, _ := strings.Cut(tail, "\n[")
	edit := func(s string) string { return field.ReplaceAllString(s, `version = "`+target+`"`) }
	if len(field.FindAllString(body, -1)) != 1 {
		return "", "", fmt.Errorf("unsupported %s layout", sectionName)
	}
	manifest = manifest[:section[1]] + edit(body) + tail[len(body):]
	if sectionName == "package" && lock == "" {
		return manifest, "", nil
	}
	needed := map[string]bool{}
	for _, m := range members {
		needed[m] = true
	}
	parts := strings.Split(lock, "[[package]]")
	for i := 1; i < len(parts); i++ {
		var pkg struct{ Name, Version, Source string }
		if e := toml.Unmarshal([]byte(parts[i]), &pkg); e != nil {
			return "", "", e
		}
		if pkg.Source != "" || !needed[pkg.Name] {
			continue
		}
		if pkg.Version != old || len(field.FindAllString(parts[i], -1)) != 1 {
			return "", "", fmt.Errorf("lock mismatch for %s", pkg.Name)
		}
		parts[i] = edit(parts[i])
		delete(needed, pkg.Name)
	}
	if len(needed) > 0 {
		return "", "", fmt.Errorf("missing local packages")
	}
	return manifest, strings.Join(parts, "[[package]]"), nil
}
