package plant

import (
	"math"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

var t0 = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

func TestSizeIsAge(t *testing.T) {
	for _, c := range []struct {
		age  time.Duration
		want Size
	}{
		{-time.Hour, Sprout}, {0, Sprout}, {day - 1, Sprout},
		{day, Young}, {7*day - 1, Young},
		{7 * day, Plant}, {30*day - 1, Plant},
		{30 * day, Shrub}, {90*day - 1, Shrub},
		{90 * day, Tree}, {1000 * day, Tree},
	} {
		if got := SizeAt(c.age); got != c.want {
			t.Errorf("SizeAt(%v) = %s, want %s", c.age, got, c.want)
		}
	}
}

func TestVigorFadesToAFloor(t *testing.T) {
	prev := 1.0
	for h := -1.0; h < 200; h += 0.1 {
		v := VigorAt(time.Duration(h*float64(time.Hour)), 10*time.Hour)
		if v > prev || prev-v > 0.01 || v < MinVigor {
			t.Fatalf("at %.1f h: %v after %v", h, v, prev)
		}
		prev = v
	}
	if prev != MinVigor {
		t.Errorf("ends at %v", prev)
	}
	if v := VigorAt(time.Hour, time.Hour); math.Abs(v-0.5) > 1e-9 {
		t.Errorf("at the delay: %v", v)
	}
}

func TestPlantOverTime(t *testing.T) {
	clk := clock.NewFake(t0)
	tp := domain.Topic{Horizon: domain.HorizonToday, CreatedAt: t0, LastUserActivityAt: t0}
	if s := Of(tp, clk.Now(), DefaultDelays); s != (State{Sprout, 1, false}) {
		t.Fatalf("new: %+v", s)
	}
	clk.Advance(2*time.Hour - 1)
	if Of(tp, clk.Now(), DefaultDelays).Wilting {
		t.Error("wilts too early")
	}
	clk.Advance(1)
	if !Of(tp, clk.Now(), DefaultDelays).Wilting {
		t.Error("does not wilt after the delay")
	}
	// Perks up as soon as it is tended, and keeps its size.
	clk.Advance(10 * day)
	tp.LastUserActivityAt = clk.Now()
	if s := Of(tp, clk.Now(), DefaultDelays); s != (State{Plant, 1, false}) {
		t.Errorf("tended: %+v", s)
	}
}

func TestDelay(t *testing.T) {
	prev := time.Duration(0)
	for _, h := range domain.Horizons {
		d := DefaultDelays.For(domain.Topic{Horizon: h}, t0)
		if d <= prev {
			t.Errorf("%s wilts after %v, not later than the previous horizon", h, d)
		}
		prev = d
	}
	m := 45
	if d := DefaultDelays.For(domain.Topic{Horizon: domain.HorizonToday, StaleAfterMinutes: &m}, t0); d != 45*time.Minute {
		t.Errorf("own delay ignored: %v", d)
	}
}

func TestRestingDoesNotCount(t *testing.T) {
	until := t0.Add(5 * day)
	tp := domain.Topic{Horizon: domain.HorizonToday, CreatedAt: t0, LastUserActivityAt: t0, DormantUntil: &until}
	for _, at := range []time.Time{t0.Add(4 * day), until, until.Add(10 * time.Minute)} {
		if s := Of(tp, at, DefaultDelays); s.Vigor != 1 || s.Wilting {
			t.Errorf("at %v: %+v", at, s)
		}
	}
	if !Of(tp, until.Add(2*time.Hour), DefaultDelays).Wilting {
		t.Error("never wilts after waking up")
	}
}

func TestPlannedPlantsRest(t *testing.T) {
	tp := domain.Topic{Horizon: domain.HorizonToday, CreatedAt: t0, LastUserActivityAt: t0}
	if err := tp.PlanNext(t0.AddDate(0, 0, 5).Format(domain.DateLayout), t0); err != nil {
		t.Fatal(err)
	}
	day := time.Date(t0.Year(), t0.Month(), t0.Day()+5, 0, 0, 0, 0, t0.Location())
	for at, wilting := range map[time.Duration]bool{-time.Hour: false, 8 * time.Hour: false, 10 * time.Hour: false, 12 * time.Hour: true} {
		if s := Of(tp, day.Add(at), DefaultDelays); s.Wilting != wilting {
			t.Errorf("%v: %+v", at, s)
		}
	}
}
