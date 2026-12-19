package ledger

import (
	"slices"
	"strings"
	"time"
)

type Filter struct{ Repository, Tag, Channel, Stage string }
type Entry struct {
	Repository, Tag, Channel string
	Event
	Duration time.Duration
}

func History(paths []string, f Filter) ([]Entry, error) {
	rows := []Entry{}
	for _, path := range paths {
		m, e := Read(path)
		if e != nil {
			return nil, e
		}
		if f.Repository != "" && f.Repository != m.Repository || f.Tag != "" && f.Tag != m.Tag || f.Channel != "" && f.Channel != m.Channel {
			continue
		}
		started := map[string]time.Time{}
		for _, ev := range m.Events {
			if f.Stage != "" && ev.Stage != f.Stage {
				continue
			}
			r := Entry{Repository: m.Repository, Tag: m.Tag, Channel: m.Channel, Event: ev}
			if ev.State == "running" {
				started[ev.Stage] = ev.At
			} else if at, ok := started[ev.Stage]; ok {
				r.Duration = ev.At.Sub(at)
				delete(started, ev.Stage)
			}
			rows = append(rows, r)
		}
	}
	slices.SortStableFunc(rows, func(a, b Entry) int {
		if c := b.At.Compare(a.At); c != 0 {
			return c
		}
		return strings.Compare(a.Repository+" "+a.Tag+" "+a.Channel, b.Repository+" "+b.Tag+" "+b.Channel)
	})
	return rows, nil
}
