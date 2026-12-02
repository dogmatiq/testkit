package testkit_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dogmatiq/dogma"
	"github.com/dogmatiq/enginekit/config"
	. "github.com/dogmatiq/enginekit/enginetest/stubs"
	. "github.com/dogmatiq/testkit"
	"github.com/dogmatiq/testkit/engine"
	"github.com/dogmatiq/testkit/fact"
	"github.com/dogmatiq/testkit/internal/testingmock"
	"github.com/dogmatiq/testkit/internal/x/xtesting"
)

func TestAdvanceTime(t *testing.T) {
	newFixture := func() (*testingmock.T, time.Time, *fact.Buffer, *Test) {
		app := &ApplicationStub{
			ConfigureFunc: func(c dogma.ApplicationConfigurer) {
				c.Identity("<app>", "140ca29b-7a05-4f26-968b-6285255e6d8a")
			},
		}

		tm := &testingmock.T{}
		startTime := time.Now()
		buf := &fact.Buffer{}

		tc := Begin(
			tm,
			app,
			StartTimeAt(startTime),
			WithUnsafeOperationOptions(
				engine.WithObserver(buf),
			),
		)

		return tm, startTime, buf, tc
	}

	t.Run("it retains the virtual time between calls", func(t *testing.T) {
		_, startTime, buf, tc := newFixture()

		tc.Prepare(
			AdvanceTime(ByDuration(1*time.Second)),
			AdvanceTime(ByDuration(1*time.Second)),
		)

		xtesting.ExpectContains[fact.Fact](
			t,
			"expected tick fact",
			buf.Facts(),
			fact.TickCycleBegun{
				EngineTime: startTime.Add(2 * time.Second),
				EnabledHandlerTypes: map[config.HandlerType]bool{
					config.AggregateHandlerType:   true,
					config.IntegrationHandlerType: false,
					config.ProcessHandlerType:     true,
					config.ProjectionHandlerType:  false,
				},
				EnabledHandlers: map[string]bool{},
			},
		)
	})

	t.Run("it fails the test if time is reversed", func(t *testing.T) {
		tm, startTime, _, tc := newFixture()
		tm.FailSilently = true

		target := startTime.Add(-1 * time.Second)

		tc.Prepare(AdvanceTime(ToTime(target)))

		if !tm.Failed() {
			t.Fatal("expected test to fail")
		}
		xtesting.ExpectContains(
			t,
			"expected failure log",
			tm.Logs,
			fmt.Sprintf("adjusting the clock to %s would reverse time", target.Format(time.RFC3339)),
		)
	})

	t.Run("it panics if the adjustment is nil", func(t *testing.T) {
		xtesting.ExpectPanic(
			t,
			"AdvanceTime(<nil>): adjustment must not be nil",
			func() {
				AdvanceTime(nil)
			},
		)
	})

	t.Run("it captures the location that the action was created", func(t *testing.T) {
		act := advanceTime(ByDuration(10 * time.Second))
		loc := act.Location()

		xtesting.Expect(t, "unexpected function name", loc.Func, "github.com/dogmatiq/testkit_test.advanceTime")
		if !strings.HasSuffix(loc.File, "/action.linenumber_test.go") {
			t.Fatalf("unexpected file: %s", loc.File)
		}
		xtesting.Expect(t, "unexpected line", loc.Line, 50)
	})

	t.Run("when there are pending deadlines", func(t *testing.T) {
		type delivery struct {
			Deadline string
			At       time.Time
		}

		type deadlineFixture struct {
			startTime  time.Time
			tm         *testingmock.T
			buf        *fact.Buffer
			tc         *Test
			deliveries []delivery
			failOn     dogma.Deadline
		}

		newDeadlineFixture := func(
			schedule func(dogma.ProcessEventScope[*ProcessRootStub], time.Time),
		) *deadlineFixture {
			fx := &deadlineFixture{
				startTime: time.Date(2100, 1, 2, 3, 4, 5, 0, time.UTC),
				tm:        &testingmock.T{},
				buf:       &fact.Buffer{},
			}

			app := &ApplicationStub{
				ConfigureFunc: func(c dogma.ApplicationConfigurer) {
					c.Identity("<app>", "6ad9b5bb-d0a1-4f6e-a6d1-a9e3a8d8e2a6")
					c.Routes(
						dogma.ViaProcess(&ProcessMessageHandlerStub[*ProcessRootStub]{
							ConfigureFunc: func(c dogma.ProcessConfigurer) {
								c.Identity("<process>", "0b8bdbd2-56f3-4b8a-9d37-3cf8a8c7a1a4")
								c.Routes(
									dogma.HandlesEvent[*EventStub[TypeA]](),
									dogma.SchedulesDeadline[*DeadlineStub[TypeA]](),
									dogma.SchedulesDeadline[*DeadlineStub[TypeB]](),
									dogma.ExecutesCommand[*CommandStub[TypeA]](),
								)
							},
							RouteEventToInstanceFunc: func(context.Context, dogma.Event) (string, bool, error) {
								return "<instance>", true, nil
							},
							HandleEventFunc: func(
								_ context.Context,
								_ *ProcessRootStub,
								s dogma.ProcessEventScope[*ProcessRootStub],
								_ dogma.Event,
							) error {
								schedule(s, s.Now())
								return nil
							},
							HandleDeadlineFunc: func(
								_ context.Context,
								_ *ProcessRootStub,
								s dogma.ProcessDeadlineScope[*ProcessRootStub],
								m dogma.Deadline,
							) error {
								if m == fx.failOn {
									return errors.New("<error>")
								}

								fx.deliveries = append(fx.deliveries, delivery{m.MessageDescription(), s.Now()})

								// The first deadline schedules another one,
								// which is due 30 minutes after the first was
								// scheduled for.
								if m == DeadlineA1 {
									s.ScheduleDeadline(DeadlineB1, s.ScheduledFor().Add(30*time.Minute))
								}

								return nil
							},
						}),
					)
				},
			}

			fx.tc = Begin(
				fx.tm,
				app,
				StartTimeAt(fx.startTime),
				WithUnsafeOperationOptions(
					engine.WithObserver(fx.buf),
				),
			)

			fx.tc.Prepare(RecordEvent(EventA1))

			return fx
		}

		scheduleAll := func(s dogma.ProcessEventScope[*ProcessRootStub], now time.Time) {
			s.ScheduleDeadline(DeadlineA3, now.Add(100*time.Hour))
			s.ScheduleDeadline(DeadlineA2, now.Add(2*time.Hour))
			s.ScheduleDeadline(DeadlineA1, now.Add(1*time.Hour))
		}

		tickTimes := func(buf *fact.Buffer) []time.Time {
			var times []time.Time
			for _, f := range buf.Facts() {
				if f, ok := f.(fact.TickCycleBegun); ok {
					times = append(times, f.EngineTime)
				}
			}
			return times
		}

		t.Run("it delivers each due deadline at its scheduled time", func(t *testing.T) {
			fx := newDeadlineFixture(scheduleAll)

			fx.tc.Prepare(AdvanceTime(ByDuration(72 * time.Hour)))

			xtesting.Expect(
				t,
				"unexpected deadline deliveries",
				fx.deliveries,
				[]delivery{
					{DeadlineA1.MessageDescription(), fx.startTime.Add(1 * time.Hour)},
					{DeadlineB1.MessageDescription(), fx.startTime.Add(90 * time.Minute)},
					{DeadlineA2.MessageDescription(), fx.startTime.Add(2 * time.Hour)},
				},
			)

			xtesting.Expect(
				t,
				"unexpected tick times",
				tickTimes(fx.buf),
				[]time.Time{
					fx.startTime.Add(1 * time.Hour),
					fx.startTime.Add(90 * time.Minute),
					fx.startTime.Add(2 * time.Hour),
					fx.startTime.Add(72 * time.Hour),
				},
			)
		})

		t.Run("it leaves deadlines that are due after the target time pending", func(t *testing.T) {
			fx := newDeadlineFixture(scheduleAll)

			fx.tc.Prepare(AdvanceTime(ByDuration(72 * time.Hour)))
			fx.deliveries = nil

			fx.tc.Prepare(AdvanceTime(ByDuration(28 * time.Hour)))

			xtesting.Expect(
				t,
				"unexpected deadline deliveries",
				fx.deliveries,
				[]delivery{
					{DeadlineA3.MessageDescription(), fx.startTime.Add(100 * time.Hour)},
				},
			)
		})

		t.Run("it delivers deadlines that are due at the target time in a single tick", func(t *testing.T) {
			fx := newDeadlineFixture(
				func(s dogma.ProcessEventScope[*ProcessRootStub], now time.Time) {
					s.ScheduleDeadline(DeadlineA2, now.Add(1*time.Hour))
				},
			)

			fx.tc.Prepare(AdvanceTime(ByDuration(1 * time.Hour)))

			xtesting.Expect(
				t,
				"unexpected deadline deliveries",
				fx.deliveries,
				[]delivery{
					{DeadlineA2.MessageDescription(), fx.startTime.Add(1 * time.Hour)},
				},
			)

			xtesting.Expect(
				t,
				"unexpected tick times",
				tickTimes(fx.buf),
				[]time.Time{
					fx.startTime.Add(1 * time.Hour),
				},
			)
		})

		t.Run("it stops stepping if handling a deadline fails", func(t *testing.T) {
			fx := newDeadlineFixture(scheduleAll)
			fx.failOn = DeadlineA1
			fx.tm.FailSilently = true

			fx.tc.Prepare(AdvanceTime(ByDuration(72 * time.Hour)))

			if !fx.tm.Failed() {
				t.Fatal("expected test to fail")
			}

			if len(fx.deliveries) != 0 {
				t.Fatalf("unexpected deadline deliveries: %v", fx.deliveries)
			}

			xtesting.Expect(
				t,
				"unexpected tick times",
				tickTimes(fx.buf),
				[]time.Time{
					fx.startTime.Add(1 * time.Hour),
				},
			)
		})

		t.Run("it does not move the clock backwards to deliver overdue deadlines", func(t *testing.T) {
			fx := newDeadlineFixture(scheduleAll)
			resumeTime := fx.startTime.Add(3 * time.Hour)

			fx.tc.DisableHandlers("<process>")
			fx.tc.Prepare(AdvanceTime(ToTime(resumeTime)))

			fx.tc.EnableHandlers("<process>")
			fx.tc.Prepare(AdvanceTime(ByDuration(1 * time.Hour)))

			xtesting.Expect(
				t,
				"unexpected deadline deliveries",
				fx.deliveries,
				[]delivery{
					{DeadlineA1.MessageDescription(), resumeTime},
					{DeadlineA2.MessageDescription(), resumeTime},
					{DeadlineB1.MessageDescription(), resumeTime},
				},
			)

			xtesting.Expect(
				t,
				"unexpected tick times",
				tickTimes(fx.buf),
				[]time.Time{
					resumeTime,
					resumeTime,
					resumeTime.Add(1 * time.Hour),
				},
			)
		})

		t.Run("it delivers due deadlines at the target time when passed InSingleTick()", func(t *testing.T) {
			fx := newDeadlineFixture(scheduleAll)
			targetTime := fx.startTime.Add(72 * time.Hour)

			fx.tc.Prepare(AdvanceTime(ByDuration(72*time.Hour), InSingleTick()))

			xtesting.Expect(
				t,
				"unexpected deadline deliveries",
				fx.deliveries,
				[]delivery{
					{DeadlineA1.MessageDescription(), targetTime},
					{DeadlineA2.MessageDescription(), targetTime},
					{DeadlineB1.MessageDescription(), targetTime},
				},
			)

			xtesting.Expect(
				t,
				"unexpected tick times",
				tickTimes(fx.buf),
				[]time.Time{
					targetTime,
				},
			)
		})
	})

	t.Run("passed a ToTime() adjustment", func(t *testing.T) {
		targetTime := time.Date(2100, 1, 2, 3, 4, 5, 6, time.UTC)

		t.Run("it advances the clock to the provided time", func(t *testing.T) {
			_, _, buf, tc := newFixture()

			tc.Prepare(AdvanceTime(ToTime(targetTime)))

			xtesting.ExpectContains[fact.Fact](
				t,
				"expected tick fact",
				buf.Facts(),
				fact.TickCycleBegun{
					EngineTime: targetTime,
					EnabledHandlerTypes: map[config.HandlerType]bool{
						config.AggregateHandlerType:   true,
						config.IntegrationHandlerType: false,
						config.ProcessHandlerType:     true,
						config.ProjectionHandlerType:  false,
					},
					EnabledHandlers: map[string]bool{},
				},
			)
		})

		t.Run("it produces the expected caption", func(t *testing.T) {
			tm, _, _, tc := newFixture()

			tc.Prepare(AdvanceTime(ToTime(targetTime)))

			xtesting.ExpectContains(
				t,
				"expected caption",
				tm.Logs,
				"--- advancing time to 2100-01-02T03:04:05Z ---",
			)
		})
	})

	t.Run("passed a ByDuration() adjustment", func(t *testing.T) {
		t.Run("it advances the clock then performs a tick", func(t *testing.T) {
			_, startTime, buf, tc := newFixture()

			tc.Prepare(AdvanceTime(ByDuration(3 * time.Second)))

			xtesting.ExpectContains[fact.Fact](
				t,
				"expected tick fact",
				buf.Facts(),
				fact.TickCycleBegun{
					EngineTime: startTime.Add(3 * time.Second),
					EnabledHandlerTypes: map[config.HandlerType]bool{
						config.AggregateHandlerType:   true,
						config.IntegrationHandlerType: false,
						config.ProcessHandlerType:     true,
						config.ProjectionHandlerType:  false,
					},
					EnabledHandlers: map[string]bool{},
				},
			)
		})

		t.Run("it produces the expected caption", func(t *testing.T) {
			tm, _, _, tc := newFixture()

			tc.Prepare(AdvanceTime(ByDuration(3 * time.Second)))

			xtesting.ExpectContains(
				t,
				"expected caption",
				tm.Logs,
				"--- advancing time by 3s ---",
			)
		})

		t.Run("it panics if the duration is negative", func(t *testing.T) {
			xtesting.ExpectPanic(
				t,
				"ByDuration(-1s): duration must not be negative",
				func() {
					ByDuration(-1 * time.Second)
				},
			)
		})
	})
}
