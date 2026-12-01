package core

import (
	"math"
	"time"
)

// Timing tells which scheduler day it is, as in Anki's sched_timing_today.
type Timing struct {
	Now int64 // seconds
	// DaysElapsed is the number of days since the collection was created.
	// Review cards store their due date in these days.
	DaysElapsed int
	// NextDayAt is the time of the next day rollover, in seconds.
	NextDayAt int64
}

func zone(minutesWest int) *time.Location {
	if minutesWest < -23*60 {
		minutesWest = -23 * 60
	}
	if minutesWest > 23*60 {
		minutesWest = 23 * 60
	}
	return time.FixedZone("", -minutesWest*60)
}

func rolloverTime(t time.Time, hour int) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, hour%24, 0, 0, 0, t.Location())
}

func civilDay(t time.Time) int64 {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// TimingAt returns the timing for a moment. utcOffsetWest is the UTC offset of
// the device at that moment, in minutes west of UTC (as JavaScript's
// Date.getTimezoneOffset returns it).
func (m Meta) TimingAt(nowSecs int64, utcOffsetWest int) Timing {
	if m.Rollover == nil {
		// v1 scheduler timing
		days := (nowSecs - m.Crt) / 86400
		return Timing{Now: nowSecs, DaysElapsed: int(days), NextDayAt: m.Crt + (days+1)*86400}
	}
	rollover := *m.Rollover
	current := zone(utcOffsetWest)
	now := time.Unix(nowSecs, 0).In(current)

	if m.CreationOffset == nil {
		crtAtRollover := rolloverTime(time.Unix(m.Crt, 0).In(current), rollover).Unix()
		next := rolloverTime(now, rollover).Unix()
		if next < nowSecs {
			next += 86400
		}
		return Timing{Now: nowSecs, DaysElapsed: int((nowSecs - crtAtRollover) / 86400), NextDayAt: next}
	}

	created := time.Unix(m.Crt, 0).In(zone(*m.CreationOffset))
	rolloverToday := rolloverTime(now, rollover)
	passed := !rolloverToday.After(now)
	next := rolloverToday
	if passed {
		next = rolloverToday.AddDate(0, 0, 1)
	}
	days := civilDay(now) - civilDay(created)
	if !passed {
		days--
	}
	if days < 0 {
		days = 0
	}
	return Timing{Now: nowSecs, DaysElapsed: int(days), NextDayAt: next.Unix()}
}

// ElapsedDaysSince returns whole days from t to the next rollover, as Anki
// counts them for FSRS.
func (t Timing) ElapsedDaysSince(secs int64) int {
	d := t.NextDayAt - secs
	if d < 0 {
		return 0
	}
	return int(d / 86400)
}

func (t Timing) secsUntilRollover() uint32 {
	d := t.NextDayAt - t.Now
	if d < 0 {
		return 0
	}
	return uint32(d)
}

func roundTo(v float64, places float64) float64 {
	f := math.Pow(10, places)
	return math.Round(v*f) / f
}
