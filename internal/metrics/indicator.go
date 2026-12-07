package metrics

import "sync"

// Indicator turns each reading's state into the state the header shows. A
// no-data warning is shown only when the previous reading said so too, so a
// restart of Prometheus or a delayed scrape does not flash a warning. Unreachable
// is shown at once. With nothing before it, a first no-data reading is shown as
// it is: "connected" would claim something nobody has seen.
type Indicator struct {
	mu          sync.Mutex
	seen        bool
	prev, shown State
	reason      string
}

// Status is what the header shows.
type Status struct {
	State  State
	Reason string
}

// Observe records a reading and returns what to show.
func (i *Indicator) Observe(s *Sample) Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	raw := s.State
	switch {
	case raw == NoData && i.seen && i.prev != NoData && i.shown != "":
		// First sign of no data after something else: keep showing that.
	default:
		i.shown, i.reason = raw, s.Reason
		if raw == Connected {
			i.reason = ""
		}
	}
	i.seen, i.prev = true, raw
	return Status{State: i.shown, Reason: i.reason}
}

// Current is the last status returned by Observe, or nil before any reading.
func (i *Indicator) Current() *Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.seen {
		return nil
	}
	return &Status{State: i.shown, Reason: i.reason}
}
