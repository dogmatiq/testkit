package testkit

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/dogmatiq/testkit/engine"
	"github.com/dogmatiq/testkit/location"
)

// AdvanceTime returns an Action that simulates the passage of time by advancing
// the test's virtual clock.
//
// This allows testing of application logic that depends on time, such as
// processes that use deadline messages and projections that use the "recorded
// at" time of events.
//
// It accepts a TimeAdjustment which calculates the amount of time that the
// clock is advanced.
//
// There are two built-in adjustment types; ToTime() and ByDuration(). Users may
// provide their own TimeAdjustment implementations that model time-related
// concepts within the application's business domain.
//
// By default, the clock steps through each deadline that is due on the way to
// the target time, so each deadline is delivered at the time it was scheduled
// for. A deadline that is scheduled while handling another deadline is also
// delivered at its scheduled time, as long as that time is not after the
// target time. Use InSingleTick() to deliver all due deadlines at the target
// time instead.
func AdvanceTime(adj TimeAdjustment, options ...AdvanceTimeOption) Action {
	if adj == nil {
		panic("AdvanceTime(<nil>): adjustment must not be nil")
	}

	act := advanceTimeAction{
		adj: adj,
		loc: location.OfCall(),
	}

	for _, opt := range options {
		opt.applyAdvanceTimeOption(&act)
	}

	return act
}

// AdvanceTimeOption applies optional settings to an AdvanceTime action.
type AdvanceTimeOption interface {
	applyAdvanceTimeOption(*advanceTimeAction)
}

type advanceTimeOptionFunc func(*advanceTimeAction)

func (f advanceTimeOptionFunc) applyAdvanceTimeOption(a *advanceTimeAction) {
	f(a)
}

// InSingleTick returns an AdvanceTimeOption that advances the clock directly
// to the target time, without stepping through the deadlines that are due
// before it.
//
// Every deadline that is due by the target time is delivered at the target
// time, as is any deadline that is scheduled while handling them, if it is
// due by the target time. This simulates an engine that delivers deadlines
// late, such as when it is recovering from downtime.
func InSingleTick() AdvanceTimeOption {
	return advanceTimeOptionFunc(func(a *advanceTimeAction) {
		a.singleTick = true
	})
}

// A TimeAdjustment describes a change to the test's virtual clock.
type TimeAdjustment interface {
	// Description returns a human-readable string that describes how the clock
	// will be advanced.
	//
	// It should complete the sentence "The clock is being advanced...". For
	// example, "by 10 seconds".
	Description() string

	// Step returns the time that the virtual clock should be set to as a result
	// of the adjustment.
	//
	// t is the virtual clock's current time.
	Step(t time.Time) time.Time
}

// ToTime returns a TimeAdjustment that advances the virtual clock to a specific
// time.
func ToTime(t time.Time) TimeAdjustment {
	return toTime(t)
}

// ByDuration returns a TimeAdjustment that advances the virtual clock by a
// fixed duration.
func ByDuration(d time.Duration) TimeAdjustment {
	if d < 0 {
		panic(fmt.Sprintf("ByDuration(%s): duration must not be negative", d))
	}

	return byDuration(d)
}

// advanceTimeAction is an implementation of Action that advances the virtual
// clock.
type advanceTimeAction struct {
	adj        TimeAdjustment
	loc        location.Location
	singleTick bool
}

func (a advanceTimeAction) Caption() string {
	return fmt.Sprintf(
		"advancing time %s",
		a.adj.Description(),
	)
}

func (a advanceTimeAction) Location() location.Location {
	return a.loc
}

func (a advanceTimeAction) ConfigurePredicate(*PredicateOptions) {
}

func (a advanceTimeAction) Do(ctx context.Context, s ActionScope) error {
	before := *s.VirtualClock
	now := a.adj.Step(before)

	if now.Before(before) {
		return fmt.Errorf(
			"adjusting the clock %s would reverse time",
			a.adj.Description(),
		)
	}

	*s.VirtualClock = now

	if !a.singleTick {
		// Tick the engine at the scheduled time of each deadline that is due
		// before the target time. The next deadline is found again after each
		// tick, because handling a deadline may schedule another. Deadlines
		// that are due exactly at the target time are delivered by the final
		// tick.
		for {
			t, ok := s.Engine.NextDeadline(s.OperationOptions...)
			if !ok || !t.Before(now) {
				break
			}

			// A deadline may have been due before the clock was advanced, for
			// example if its handler was disabled at the time. Never move the
			// clock backwards to deliver it.
			if t.Before(before) {
				t = before
			}

			if err := a.tick(ctx, s, t); err != nil {
				return err
			}
		}
	}

	return a.tick(ctx, s, now)
}

// tick performs a single engine tick at the given time.
func (a advanceTimeAction) tick(
	ctx context.Context,
	s ActionScope,
	now time.Time,
) error {
	// There is already an engine.WithCurrentTime() based on the virtual clock
	// in the options slice. Override it for this one engine tick.
	options := append(
		slices.Clip(s.OperationOptions),
		engine.WithCurrentTime(now),
	)

	return s.Engine.Tick(ctx, options...)
}

// toTime is a ClockMutation that advances the clock to a specific time.
type toTime time.Time

func (t toTime) Description() string {
	return fmt.Sprintf(
		"to %s",
		time.Time(t).Format(time.RFC3339),
	)
}

func (t toTime) Step(time.Time) time.Time {
	return time.Time(t)
}

// ByDuration is a ClockMutation that advances the clock by a fixed duration.
type byDuration time.Duration

func (d byDuration) Description() string {
	return fmt.Sprintf(
		"by %s",
		time.Duration(d),
	)
}

func (d byDuration) Step(before time.Time) time.Time {
	return before.Add(time.Duration(d))
}
