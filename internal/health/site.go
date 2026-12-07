package health

import (
	"fmt"
	"sync/atomic"
)

// The checks a site wrote itself (package siterules) run after the built-in
// ones and are set once, before the first request is served. They are kept
// apart from the registry so Checks lists only the built-in ones, which have
// documentation pages.
var site atomic.Pointer[SiteSet]

// runSite runs a check the site wrote. Whatever it does, the other checks still
// run: a check that fails is a notice, never a clean result.
func runSite(c Check, in Input) (out Output) {
	defer func() {
		if r := recover(); r != nil {
			out = Output{Notices: []string{fmt.Sprintf("%s stopped with an error (%v), so it is not shown as healthy.", c.ID, r)}}
		}
	}()
	return c.Run(in)
}

// SiteSet is the site's checks as one evaluation sees them.
type SiteSet interface {
	// Begin starts one evaluation. It returns the checks to run and a function
	// that, after they have run, returns the notices about the evaluation as a
	// whole.
	Begin() (checks []Check, end func() []string)
}

// SetSite sets the site's checks. nil removes them.
func SetSite(s SiteSet) {
	if s == nil {
		site.Store(nil)
		return
	}
	site.Store(&s)
}
