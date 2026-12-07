// Package reports holds the right-sizing, licence and showback reports. Each is a
// table of the registry, so its filters, CSV and workbook sheet come with it, and
// a short summary computed from the table's own rows, so a number and the rows
// behind it cannot disagree.
package reports

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sync"
	"unicode/utf8"

	"github.com/neil1taylor/virtlens/internal/metrics"
)

// Settings are the thresholds and rates the reports use. They come from flags and
// are shown on the page.
type Settings struct {
	// CPUPercent: suggest fewer vCPUs when the 95th-percentile CPU use is below
	// this percent of the VM's vCPUs [20].
	CPUPercent int
	// MemoryPercent: suggest less memory when the average guest memory in use is
	// below this percent of the guest's memory [40].
	MemoryPercent int
	// StoppedDays: a VM stopped for more than this many days is flagged [30].
	StoppedDays int
	// WindowDays is how far back usage is read [7].
	WindowDays int
	// MinDataDays is how many days of data a VM needs before a usage suggestion is
	// made [7]; it cannot exceed the window.
	MinDataDays int
	// Rates are the default unit rates of the showback report.
	Rates Rates
	// CapacityCPURatio is how many vCPUs the capacity report counts per allocatable
	// core of a node [1].
	CapacityCPURatio float64
	// CapacityVCPUs and CapacityMemoryGiB are the size of the capacity report's own
	// "custom" VM [2 vCPUs, 8 GiB].
	CapacityVCPUs     int
	CapacityMemoryGiB int
}

// Rates are unit rates per month, in a currency that is only a label. A nil rate
// is one not given: nothing is worked out from it.
type Rates struct {
	Currency        string
	VCPUMonth       *float64
	MemoryGiBMonth  *float64
	StorageGiBMonth *float64
}

// DefaultSettings are VirtLens's own thresholds.
func DefaultSettings() Settings {
	return Settings{CPUPercent: 20, MemoryPercent: 40, StoppedDays: 30, WindowDays: 7, MinDataDays: 7,
		CapacityCPURatio: 1, CapacityVCPUs: 2, CapacityMemoryGiB: 8}
}

// maxRate keeps a typed rate from overflowing a sum.
const maxRate = 1e9

// Validate says why the settings cannot work, or returns nil.
func (s Settings) Validate() error {
	switch {
	case s.CPUPercent < 1 || s.CPUPercent > 100:
		return errors.New("--rightsize-cpu-percent is 1 to 100")
	case s.MemoryPercent < 1 || s.MemoryPercent > 100:
		return errors.New("--rightsize-memory-percent is 1 to 100")
	case s.StoppedDays < 1:
		return errors.New("--rightsize-stopped-days is at least 1")
	case s.WindowDays < 1 || s.WindowDays > metrics.MaxWindowDays:
		return fmt.Errorf("--rightsize-window-days is 1 to %d", metrics.MaxWindowDays)
	case s.MinDataDays < 1 || s.MinDataDays > s.WindowDays:
		return errors.New("--rightsize-min-days is at least 1 and at most the window")
	case math.IsNaN(s.CapacityCPURatio) || s.CapacityCPURatio < 0.1 || s.CapacityCPURatio > 20:
		return errors.New("--capacity-cpu-ratio is 0.1 to 20")
	case s.CapacityVCPUs < 1 || s.CapacityVCPUs > 1024:
		return errors.New("--capacity-vcpus is 1 to 1024")
	case s.CapacityMemoryGiB < 1 || s.CapacityMemoryGiB > 16384:
		return errors.New("--capacity-memory-gib is 1 to 16384")
	}
	return s.Rates.Validate()
}

const (
	maxCurrencyLength = 8
	currencyPatternRE = `^[\p{L}\p{Sc}]*$`
)

var currencyPattern = regexp.MustCompile(currencyPatternRE)

// CurrencyRule is the rule a currency label must meet, published with the showback report so that each
// front end checks what the server checks without a rule of its own. Pattern is a regular expression
// in the syntax both Go and a browser read, matched with Unicode mode; MaxLength counts characters.
type CurrencyRule struct {
	Pattern   string `json:"pattern"`
	MaxLength int    `json:"maxLength"`
	Message   string `json:"message"`
}

// PublishedCurrencyRule is the one rule Validate applies, in the form the API publishes.
func PublishedCurrencyRule() CurrencyRule {
	return CurrencyRule{
		Pattern:   currencyPatternRE,
		MaxLength: maxCurrencyLength,
		Message:   fmt.Sprintf("The currency label is at most %d letters or currency symbols.", maxCurrencyLength),
	}
}

// Validate says why the rates cannot be used, or returns nil.
func (r Rates) Validate() error {
	for _, v := range []*float64{r.VCPUMonth, r.MemoryGiBMonth, r.StorageGiBMonth} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || *v > maxRate) {
			return fmt.Errorf("a rate is 0 to %g", maxRate)
		}
	}
	if utf8.RuneCountInString(r.Currency) > maxCurrencyLength || !currencyPattern.MatchString(r.Currency) {
		return errors.New("the currency label is at most 8 letters or currency symbols")
	}
	return nil
}

var (
	mu      sync.RWMutex
	current = DefaultSettings()
)

// Configure sets the settings the reports use, once at start. It refuses settings that cannot work.
func Configure(s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	mu.Lock()
	current = s
	mu.Unlock()
	return nil
}

// Current is the settings in force.
func Current() Settings {
	mu.RLock()
	defer mu.RUnlock()
	return current
}
