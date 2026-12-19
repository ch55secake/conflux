package release

import (
	"fmt"
	"github.com/Masterminds/semver/v3"
	"github.com/ch55secake/conflux/internal/ledger"
	"maps"
	"slices"
	"strings"
	"time"
)

func Channel(channel, version string) error {
	v, e := semver.StrictNewVersion(version)
	if e != nil {
		return e
	}
	pre, _, _ := strings.Cut(v.Prerelease(), ".")
	switch channel {
	case "stable":
		if pre == "" && v.Metadata() == "" {
			return nil
		}
	case "development", "canary", "beta", "nightly":
		if pre == channel {
			return nil
		}
	case "prerelease":
		if pre != "" && v.Metadata() == "" {
			return nil
		}
	}
	return fmt.Errorf("version %s does not belong to channel %s", version, channel)
}

// Promote creates a separate record. Reuse requires identical output names,
// an explicit compatibility decision and a new verification on the target.
func Promote(m ledger.Manifest, dir, channel, tag string, expected []string, compatible bool) (ledger.Manifest, error) {
	if !strings.HasPrefix(tag, "v") || Channel(channel, tag[1:]) != nil || channel == m.Channel {
		return ledger.Manifest{}, fmt.Errorf("invalid promotion")
	}
	src, e := semver.StrictNewVersion(strings.TrimPrefix(m.Tag, "v"))
	if e != nil {
		return ledger.Manifest{}, e
	}
	dst, e := semver.StrictNewVersion(tag[1:])
	if e != nil || !dst.GreaterThan(src) {
		return ledger.Manifest{}, fmt.Errorf("promotion must advance")
	}
	verified := false
	for _, ev := range m.Events {
		if ev.Stage == "verify" {
			verified = ev.State == "ok"
		}
	}
	if !verified {
		return ledger.Manifest{}, fmt.Errorf("source not verified")
	}
	if e = m.Check(dir); e != nil {
		return ledger.Manifest{}, e
	}
	from := m.Tag
	m.Tag = tag
	m.Channel = channel
	m.Expected = expected
	m.Events = []ledger.Event{{At: time.Now().UTC(), Stage: "promotion", State: "ok", Detail: from}}
	if !compatible || !slices.Equal(slices.Sorted(maps.Keys(m.Assets)), slices.Sorted(slices.Values(expected))) {
		m.Assets = nil
	}
	return m, nil
}
