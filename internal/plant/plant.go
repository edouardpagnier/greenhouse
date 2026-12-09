// Package plant turns a topic into what its plant looks like: size is age,
// vigor is recent attention. It is pure; the results are never stored.
package plant

import (
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// Size is a growth stage.
type Size string

const (
	Sprout Size = "sprout"
	Young  Size = "young"
	Plant  Size = "plant"
	Shrub  Size = "shrub"
	Tree   Size = "tree"
)

const day = 24 * time.Hour

// growth lists the age at which each stage ends. Older topics are trees.
var growth = []struct {
	until time.Duration
	size  Size
}{
	{day, Sprout},
	{7 * day, Young},
	{30 * day, Plant},
	{90 * day, Shrub},
}

// wiltAfter is how long a topic can be left aside before it wilts.
var wiltAfter = map[domain.Horizon]time.Duration{
	domain.HorizonToday:   2 * time.Hour,
	domain.HorizonWeek:    day,
	domain.HorizonMonth:   3 * day,
	domain.HorizonSomeday: 14 * day,
}

// MinVigor is the floor: a plant never dies.
const MinVigor = 0.15

// vigorCurve gives the vigor for the time left aside, in multiples of the
// wilting delay, with straight lines in between. Plants stay fresh for a
// while, are visibly pale when they start wilting, then droop slowly.
var vigorCurve = []struct{ delays, vigor float64 }{
	{0.25, 1},
	{1, 0.5},
	{3, MinVigor},
}

// State is what the UI needs to draw a plant.
type State struct {
	Size  Size
	Vigor float64 // MinVigor to 1
	// Wilting is true once the topic has been left aside longer than its
	// delay.
	Wilting bool
}

// Of computes a topic's plant at time now.
func Of(t domain.Topic, now time.Time) State {
	s := State{Size: SizeAt(now.Sub(t.CreatedAt)), Vigor: 1}
	if t.IsDormant(now) {
		return s // resting on purpose
	}
	since := t.LastUserActivityAt
	if t.DormantUntil != nil && t.DormantUntil.After(since) {
		since = *t.DormantUntil // the time spent resting does not count
	}
	aside, delay := now.Sub(since), Delay(t)
	s.Vigor = VigorAt(aside, delay)
	s.Wilting = aside >= delay
	return s
}

// Delay is how long the topic can be left aside before it wilts: its own
// setting, or the default of its horizon.
func Delay(t domain.Topic) time.Duration {
	if t.StaleAfterMinutes != nil && *t.StaleAfterMinutes > 0 {
		return time.Duration(*t.StaleAfterMinutes) * time.Minute
	}
	if d, ok := wiltAfter[t.Horizon]; ok {
		return d
	}
	return wiltAfter[domain.HorizonSomeday]
}

// SizeAt returns the growth stage for an age.
func SizeAt(age time.Duration) Size {
	for _, g := range growth {
		if age < g.until {
			return g.size
		}
	}
	return Tree
}

// VigorAt returns the vigor of a topic left aside for some time. delay must
// be positive.
func VigorAt(aside, delay time.Duration) float64 {
	x := float64(aside) / float64(delay)
	prev := vigorCurve[0]
	if x <= prev.delays {
		return prev.vigor
	}
	for _, p := range vigorCurve[1:] {
		if x <= p.delays {
			return prev.vigor + (p.vigor-prev.vigor)*(x-prev.delays)/(p.delays-prev.delays)
		}
		prev = p
	}
	return MinVigor
}
