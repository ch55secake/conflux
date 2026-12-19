package brew

import (
	"fmt"
	"time"
)

type Policy struct {
	Quiet   string `toml:"quiet_period"`
	Maximum string `toml:"maximum_delay"`
}
type Window struct{ First, Latest, Due time.Time }

// Schedule derives deadlines from publication times, never polling times.
// First is reset only when distribution catches up.
func (p Policy) Schedule(first, latest time.Time) (Window, error) {
	if first.IsZero() || latest.Before(first) {
		return Window{}, fmt.Errorf("invalid pending interval")
	}
	if p.Quiet == "" && p.Maximum == "" {
		return Window{first, latest, latest}, nil
	}
	quiet, e := time.ParseDuration(p.Quiet)
	if e != nil || quiet < 0 {
		return Window{}, fmt.Errorf("invalid quiet_period")
	}
	maximum, e := time.ParseDuration(p.Maximum)
	if e != nil || maximum <= 0 {
		return Window{}, fmt.Errorf("invalid maximum_delay")
	}
	due := latest.Add(quiet)
	if deadline := first.Add(maximum); deadline.Before(due) {
		due = deadline
	}
	return Window{first, latest, due}, nil
}
func (w Window) Ready(now time.Time) bool {
	return !w.Due.IsZero() && !now.Before(w.Latest) && !now.Before(w.Due)
}
func (w Window) Latency(merged time.Time) (time.Duration, error) {
	if w.Latest.IsZero() || merged.Before(w.Latest) {
		return 0, fmt.Errorf("invalid distribution timestamp")
	}
	return merged.Sub(w.Latest), nil
}
