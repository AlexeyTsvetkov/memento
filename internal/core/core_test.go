package core

import (
	"math"
	"testing"
)

func intPtr(v int) *int { return &v }

// Values from a real collection: created in UTC+2 with rollover at 4:00.
var testMeta = Meta{Crt: 1787968800, CreationOffset: intPtr(-120), Rollover: intPtr(4), LearnAheadSecs: 1200}

func TestTiming(t *testing.T) {
	tm := testMeta.TimingAt(1796042652, -60)
	if tm.DaysElapsed != 93 {
		t.Errorf("DaysElapsed = %d, want 93", tm.DaysElapsed)
	}
	if tm.NextDayAt != 1796094000 {
		t.Errorf("NextDayAt = %d, want 1796094000", tm.NextDayAt)
	}
	// One second before the rollover is still the same day.
	before := testMeta.TimingAt(tm.NextDayAt-1, -60)
	after := testMeta.TimingAt(tm.NextDayAt, -60)
	if before.DaysElapsed != 93 || after.DaysElapsed != 94 {
		t.Errorf("around rollover: %d, %d; want 93, 94", before.DaysElapsed, after.DaysElapsed)
	}
}

func TestFSRSNewCard(t *testing.T) {
	f := NewFSRS(nil)
	s := f.NextStates(nil, 0.9, 0)
	if got := s.Good.Memory.Stability; math.Abs(got-2.3065) > 1e-4 {
		t.Errorf("good stability = %v, want 2.3065", got)
	}
	if got := s.Good.Memory.Difficulty; math.Abs(got-2.1181) > 1e-3 {
		t.Errorf("good difficulty = %v, want 2.118", got)
	}
	// With 90% retention, the interval equals the stability.
	if got := s.Good.Interval; math.Abs(float64(got)-2.3065) > 1e-3 {
		t.Errorf("good interval = %v, want 2.3065", got)
	}
	if !(s.Again.Interval < s.Hard.Interval && s.Hard.Interval < s.Good.Interval && s.Good.Interval < s.Easy.Interval) {
		t.Errorf("intervals not increasing: %+v", s)
	}
}
