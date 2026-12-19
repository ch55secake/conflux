package brew

import (
	"testing"
	"time"
)

func TestBurst(t *testing.T) {
	first := time.Unix(1000, 0)
	p := Policy{"10m", "30m"}
	for _, delta := range []time.Duration{0, 9 * time.Minute, 18 * time.Minute, 27 * time.Minute, 36 * time.Minute} {
		latest := first.Add(delta)
		w, e := p.Schedule(first, latest)
		if e != nil {
			t.Fatal(e)
		}
		if w.Ready(latest) != (delta >= 30*time.Minute) || !w.Ready(latest.Add(10*time.Minute)) {
			t.Fatal(w)
		}
		lag, e := w.Latency(latest.Add(time.Minute))
		if e != nil || lag != time.Minute {
			t.Fatal(lag, e)
		}
	}
	if _, e := (Policy{Quiet: "30m"}).Schedule(first, first); e == nil {
		t.Fatal("uncapped")
	}
}
