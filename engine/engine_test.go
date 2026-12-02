package engine_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/dogmatiq/dogma"
	"github.com/dogmatiq/enginekit/config"
	"github.com/dogmatiq/enginekit/config/runtimeconfig"
	. "github.com/dogmatiq/enginekit/enginetest/stubs"
	. "github.com/dogmatiq/testkit/engine"
	"github.com/dogmatiq/testkit/envelope"
	"github.com/dogmatiq/testkit/fact"
	"github.com/dogmatiq/testkit/internal/fixtures"
	"github.com/dogmatiq/testkit/internal/x/xtesting"
)

type (
	engineAggregateCommand          = CommandStub[TypeA]
	engineIntegrationCommand        = CommandStub[TypeB]
	engineAggregateEvent            = EventStub[TypeA]
	engineForeignEventForProcess    = EventStub[TypeC]
	engineForeignEventForProjection = EventStub[TypeD]
)

type engineFixture struct {
	aggregate   *AggregateMessageHandlerStub[*AggregateRootStub]
	process     *ProcessMessageHandlerStub[*ProcessRootStub]
	integration *IntegrationMessageHandlerStub
	projection  *ProjectionMessageHandlerStub
	disabled    *ProjectionMessageHandlerStub
	cfg         *config.Application
	engine      *Engine
}

func newEngineFixture() *engineFixture {
	fx := &engineFixture{}

	fx.aggregate = &AggregateMessageHandlerStub[*AggregateRootStub]{
		ConfigureFunc: func(c dogma.AggregateConfigurer) {
			c.Identity("<aggregate>", "c72c106b-771e-42f8-b3e6-05452d4002ed")
			c.Routes(
				dogma.HandlesCommand[*engineAggregateCommand](),
				dogma.RecordsEvent[*engineAggregateEvent](),
			)
		},
		RouteCommandToInstanceFunc: func(dogma.Command) string {
			return "<instance>"
		},
	}

	fx.process = &ProcessMessageHandlerStub[*ProcessRootStub]{
		ConfigureFunc: func(c dogma.ProcessConfigurer) {
			c.Identity("<process>", "4721492d-7fa3-4cfa-9f0f-a3cb1f95933e")
			c.Routes(
				dogma.HandlesEvent[*engineForeignEventForProcess](),
				dogma.HandlesEvent[*engineAggregateEvent](),
				dogma.ExecutesCommand[*engineIntegrationCommand](),
				dogma.SchedulesDeadline[*DeadlineStub[TypeA]](),
			)
		},
		RouteEventToInstanceFunc: func(context.Context, dogma.Event) (string, bool, error) {
			return "<instance>", true, nil
		},
	}

	fx.integration = &IntegrationMessageHandlerStub{
		ConfigureFunc: func(c dogma.IntegrationConfigurer) {
			c.Identity("<integration>", "8b840c55-0b04-4107-bd4c-c69052c9fca3")
			c.Routes(
				dogma.HandlesCommand[*engineIntegrationCommand](),
				dogma.RecordsEvent[*EventStub[TypeB]](),
			)
		},
	}

	fx.projection = &ProjectionMessageHandlerStub{
		ConfigureFunc: func(c dogma.ProjectionConfigurer) {
			c.Identity("<projection>", "f2b324d6-74f1-409e-8b28-8e44454037a9")
			c.Routes(
				dogma.HandlesEvent[*engineForeignEventForProjection](),
				dogma.HandlesEvent[*engineAggregateEvent](),
			)
		},
	}

	fx.disabled = &ProjectionMessageHandlerStub{
		ConfigureFunc: func(c dogma.ProjectionConfigurer) {
			c.Identity("<disabled-projection>", "06426c1f-788d-4852-9a3f-c77580dafaed")
			c.Routes(
				dogma.HandlesEvent[*engineForeignEventForProjection](),
			)
			c.Disable()
		},
	}

	app := &ApplicationStub{
		ConfigureFunc: func(c dogma.ApplicationConfigurer) {
			c.Identity("<app>", "9bc07eeb-5821-4649-941a-d931c8c88cb9")
			c.Routes(
				dogma.ViaAggregate(fx.aggregate),
				dogma.ViaProcess(fx.process),
				dogma.ViaIntegration(fx.integration),
				dogma.ViaProjection(fx.projection),
				dogma.ViaProjection(fx.disabled),
			)
		},
	}

	fx.cfg = runtimeconfig.FromApplication(app)
	fx.engine = MustNew(fx.cfg)

	return fx
}

func TestEngine_Dispatch(t *testing.T) {
	t.Run("it allows dispatching commands", func(t *testing.T) {
		fx := newEngineFixture()
		called := false
		fx.aggregate.HandleCommandFunc = func(*AggregateRootStub, dogma.AggregateCommandScope[*AggregateRootStub], dogma.Command) {
			called = true
		}

		err := fx.engine.Dispatch(context.Background(), &engineAggregateCommand{})
		if err != nil {
			t.Fatal(err)
		}
		if !called {
			t.Fatal("expected HandleCommand to be called")
		}
	})

	t.Run("it validates commands with a scope that has the operation time", func(t *testing.T) {
		fx := newEngineFixture()
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		m := &fixtures.ScopeCapturingCommand{}

		// The message has no routes, so Dispatch() returns an error. Validation
		// happens before routing, which is all that this test is concerned with.
		fx.engine.Dispatch(context.Background(), m, WithCurrentTime(now)) //nolint:errcheck

		if !m.Scope.IsNew() {
			t.Error("IsNew() should return true")
		}
		xtesting.Expect(t, "unexpected ExecutedAt()", m.Scope.ExecutedAt(), now)
	})

	t.Run("it validates events with a scope that has the operation time", func(t *testing.T) {
		fx := newEngineFixture()
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		m := &fixtures.ScopeCapturingEvent{}

		// The message has no routes, so Dispatch() returns an error. Validation
		// happens before routing, which is all that this test is concerned with.
		fx.engine.Dispatch(context.Background(), m, WithCurrentTime(now)) //nolint:errcheck

		if !m.Scope.IsNew() {
			t.Error("IsNew() should return true")
		}
		xtesting.Expect(t, "unexpected RecordedAt()", m.Scope.RecordedAt(), now)
	})

	t.Run("it allows dispatching events", func(t *testing.T) {
		fx := newEngineFixture()
		called := false
		fx.projection.HandleEventFunc = func(_ context.Context, s dogma.ProjectionEventScope, _ dogma.Event) (uint64, error) {
			called = true
			return s.Offset() + 1, nil
		}

		err := fx.engine.Dispatch(context.Background(), &engineForeignEventForProjection{})
		if err != nil {
			t.Fatal(err)
		}
		if !called {
			t.Fatal("expected HandleEvent to be called")
		}
	})

	t.Run("it passes the same message ID to every handler of a message", func(t *testing.T) {
		fx := newEngineFixture()
		fx.aggregate.HandleCommandFunc = func(
			_ *AggregateRootStub,
			s dogma.AggregateCommandScope[*AggregateRootStub],
			_ dogma.Command,
		) {
			s.RecordEvent(&engineAggregateEvent{})
		}

		var processID, projectionID uuid.UUID
		fx.process.HandleEventFunc = func(
			_ context.Context,
			_ *ProcessRootStub,
			s dogma.ProcessEventScope[*ProcessRootStub],
			_ dogma.Event,
		) error {
			processID = s.MessageID()
			return nil
		}
		fx.projection.HandleEventFunc = func(
			_ context.Context,
			s dogma.ProjectionEventScope,
			_ dogma.Event,
		) (uint64, error) {
			projectionID = s.MessageID()
			return s.Offset() + 1, nil
		}

		err := fx.engine.Dispatch(context.Background(), &engineAggregateCommand{})
		if err != nil {
			t.Fatal(err)
		}

		if processID == uuid.Nil() {
			t.Fatal("expected the process to receive a message ID that is not the nil UUID")
		}
		xtesting.Expect(t, "unexpected message ID", projectionID, processID)
	})

	t.Run("it skips handlers that are disabled by type", func(t *testing.T) {
		fx := newEngineFixture()
		fx.aggregate.HandleCommandFunc = func(*AggregateRootStub, dogma.AggregateCommandScope[*AggregateRootStub], dogma.Command) {
			t.Fatal("unexpected call")
		}

		now := time.Now()
		buf := &fact.Buffer{}
		err := fx.engine.Dispatch(
			context.Background(),
			&engineAggregateCommand{},
			WithCurrentTime(now),
			WithObserver(buf),
			EnableAggregates(false),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<aggregate>")
		xtesting.ExpectContains[fact.Fact](
			t,
			"expected HandlingSkipped fact",
			buf.Facts(),
			fact.HandlingSkipped{
				Handler: h,
				Envelope: &envelope.Envelope{
					Message:   &engineAggregateCommand{},
					CreatedAt: now,
				},
				Reason: fact.HandlerTypeDisabled,
			},
			xtesting.IgnoreEnvelopeIDs,
		)

		// The engine gives the dispatched message a random ID, so check how
		// its IDs relate instead of their values.
		for _, f := range buf.Facts() {
			if f, ok := f.(fact.HandlingSkipped); ok {
				xtesting.Expect(t, "unexpected causation ID", f.Envelope.CausationID, f.Envelope.MessageID)
				xtesting.Expect(t, "unexpected correlation ID", f.Envelope.CorrelationID, f.Envelope.MessageID)
			}
		}
	})

	t.Run("it skips handlers that are disabled by name", func(t *testing.T) {
		fx := newEngineFixture()
		fx.aggregate.HandleCommandFunc = func(*AggregateRootStub, dogma.AggregateCommandScope[*AggregateRootStub], dogma.Command) {
			t.Fatal("unexpected call")
		}

		now := time.Now()
		buf := &fact.Buffer{}
		err := fx.engine.Dispatch(
			context.Background(),
			&engineAggregateCommand{},
			WithCurrentTime(now),
			WithObserver(buf),
			EnableHandler("<aggregate>", false),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<aggregate>")
		xtesting.ExpectContains[fact.Fact](
			t,

			"expected HandlingSkipped fact",
			buf.Facts(),
			fact.HandlingSkipped{
				Handler: h,
				Envelope: &envelope.Envelope{
					Message:   &engineAggregateCommand{},
					CreatedAt: now,
				},
				Reason: fact.IndividualHandlerDisabled,
			},
			xtesting.IgnoreEnvelopeIDs,
		)

		// The engine gives the dispatched message a random ID, so check how
		// its IDs relate instead of their values.
		for _, f := range buf.Facts() {
			if f, ok := f.(fact.HandlingSkipped); ok {
				xtesting.Expect(t, "unexpected causation ID", f.Envelope.CausationID, f.Envelope.MessageID)
				xtesting.Expect(t, "unexpected correlation ID", f.Envelope.CorrelationID, f.Envelope.MessageID)
			}
		}
	})

	t.Run("it does not skip handlers that are enabled by name", func(t *testing.T) {
		fx := newEngineFixture()
		called := false
		fx.aggregate.HandleCommandFunc = func(*AggregateRootStub, dogma.AggregateCommandScope[*AggregateRootStub], dogma.Command) {
			called = true
		}

		err := fx.engine.Dispatch(
			context.Background(),
			&engineAggregateCommand{},
			EnableHandler("<aggregate>", false),
			EnableHandler("<aggregate>", true),
		)
		if err != nil {
			t.Fatal(err)
		}
		if !called {
			t.Fatal("expected HandleCommand to be called")
		}
	})

	t.Run("it always returns context errors even if other errors occur", func(t *testing.T) {
		fx := newEngineFixture()
		ctx, cancel := context.WithCancel(context.Background())

		fx.integration.HandleCommandFunc = func(context.Context, dogma.IntegrationCommandScope, dogma.Command) error {
			cancel()
			return errors.New("<error>")
		}

		err := fx.engine.Dispatch(ctx, &engineIntegrationCommand{})
		xtesting.Expect(t, "unexpected error", err, context.Canceled)
	})

	t.Run("it adds handler details to controller errors", func(t *testing.T) {
		fx := newEngineFixture()
		fx.integration.HandleCommandFunc = func(context.Context, dogma.IntegrationCommandScope, dogma.Command) error {
			return errors.New("<error>")
		}

		err := fx.engine.Dispatch(context.Background(), &engineIntegrationCommand{})
		if err == nil || err.Error() != "<integration> integration: <error>" {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("it panics if the message is invalid", func(t *testing.T) {
		fx := newEngineFixture()
		xtesting.ExpectPanic(
			t,
			"cannot dispatch invalid *stubs.CommandStub[TypeA] message: <invalid>",
			func() {
				fx.engine.Dispatch( //nolint:errcheck
					context.Background(),
					&engineAggregateCommand{ValidationError: "<invalid>"},
				)
			},
		)
	})

	t.Run("it skips the dispatch cycle if the message type is not handled", func(t *testing.T) {
		cases := []struct {
			Name    string
			Message dogma.Message
			Reason  fact.DispatchCycleSkipReason
			Error   string
		}{
			{
				Name:    "unrouted type",
				Message: CommandX1,
				Reason:  fact.UnroutedMessageType,
				Error:   "no handlers within the application have routes for the *stubs.CommandStub[TypeX] command",
			},
			{
				Name:    "type that is only produced",
				Message: EventB1,
				Reason:  fact.OutboundOnlyMessageType,
				Error:   "no handlers within the application have inbound routes for the *stubs.EventStub[TypeB] event, it is only ever recorded",
			},
		}

		for _, c := range cases {
			t.Run(c.Name, func(t *testing.T) {
				fx := newEngineFixture()
				buf := &fact.Buffer{}

				err := fx.engine.Dispatch(
					context.Background(),
					c.Message,
					WithObserver(buf),
				)
				if err == nil {
					t.Fatal("expected an error")
				}
				xtesting.Expect(t, "unexpected error", err.Error(), c.Error)

				var skipped []fact.DispatchCycleSkipped
				for _, f := range buf.Facts() {
					switch x := f.(type) {
					case fact.DispatchCycleSkipped:
						skipped = append(skipped, x)
					case fact.DispatchCycleBegun, fact.DispatchCycleCompleted:
						t.Fatalf("unexpected fact: %T", f)
					}
				}
				if len(skipped) != 1 {
					t.Fatalf("expected exactly 1 DispatchCycleSkipped fact, got %d", len(skipped))
				}
				xtesting.Expect(t, "unexpected message", skipped[0].Envelope.Message, c.Message)
				xtesting.Expect(t, "unexpected reason", skipped[0].Reason, c.Reason)
			})
		}
	})
}

func TestEngine_NextDeadline(t *testing.T) {
	setup := func(t *testing.T) (*engineFixture, time.Time) {
		t.Helper()

		fx := newEngineFixture()
		now := time.Now()
		t1Time := now.Add(1 * time.Hour)

		fx.process.HandleEventFunc = func(
			_ context.Context,
			_ *ProcessRootStub,
			s dogma.ProcessEventScope[*ProcessRootStub],
			_ dogma.Event,
		) error {
			s.ScheduleDeadline(DeadlineA2, now.Add(2*time.Hour))
			s.ScheduleDeadline(DeadlineA1, t1Time)
			return nil
		}

		if err := fx.engine.Dispatch(
			context.Background(),
			&engineForeignEventForProcess{},
			WithCurrentTime(now),
		); err != nil {
			t.Fatal(err)
		}

		return fx, t1Time
	}

	t.Run("it returns false if there are no pending deadlines", func(t *testing.T) {
		fx := newEngineFixture()

		if _, ok := fx.engine.NextDeadline(); ok {
			t.Fatal("expected no pending deadlines")
		}
	})

	t.Run("it returns the time of the earliest pending deadline", func(t *testing.T) {
		fx, t1Time := setup(t)

		got, ok := fx.engine.NextDeadline()
		if !ok {
			t.Fatal("expected a pending deadline")
		}

		if !got.Equal(t1Time) {
			t.Fatalf("unexpected deadline time: got %s, want %s", got, t1Time)
		}
	})

	t.Run("it ignores deadlines of disabled handlers", func(t *testing.T) {
		fx, _ := setup(t)

		if _, ok := fx.engine.NextDeadline(EnableProcesses(false)); ok {
			t.Fatal("expected no pending deadlines")
		}

		if _, ok := fx.engine.NextDeadline(EnableHandler("<process>", false)); ok {
			t.Fatal("expected no pending deadlines")
		}
	})

	t.Run("it returns false after the engine is reset", func(t *testing.T) {
		fx, _ := setup(t)
		fx.engine.Reset()

		if _, ok := fx.engine.NextDeadline(); ok {
			t.Fatal("expected no pending deadlines")
		}
	})
}

func TestEngine_Tick(t *testing.T) {
	t.Run("it skips handlers that are disabled by type", func(t *testing.T) {
		fx := newEngineFixture()
		buf := &fact.Buffer{}
		err := fx.engine.Tick(
			context.Background(),
			WithObserver(buf),
			EnableAggregates(false),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<aggregate>")
		xtesting.ExpectContains[fact.Fact](
			t,

			"expected TickSkipped fact",
			buf.Facts(),
			fact.TickSkipped{
				Handler: h,
				Reason:  fact.HandlerTypeDisabled,
			},
		)
	})

	t.Run("it skips handlers that are disabled by name", func(t *testing.T) {
		fx := newEngineFixture()
		buf := &fact.Buffer{}
		err := fx.engine.Tick(
			context.Background(),
			WithObserver(buf),
			EnableHandler("<aggregate>", false),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<aggregate>")
		xtesting.ExpectContains[fact.Fact](
			t,

			"expected TickSkipped fact",
			buf.Facts(),
			fact.TickSkipped{
				Handler: h,
				Reason:  fact.IndividualHandlerDisabled,
			},
		)
	})

	t.Run("it does not skip handlers that are enabled by name", func(t *testing.T) {
		fx := newEngineFixture()
		buf := &fact.Buffer{}
		err := fx.engine.Tick(
			context.Background(),
			WithObserver(buf),
			EnableHandler("<aggregate>", false),
			EnableHandler("<aggregate>", true),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<aggregate>")
		xtesting.ExpectContains[fact.Fact](
			t,

			"expected TickBegun fact",
			buf.Facts(),
			fact.TickBegun{
				Handler: h,
			},
		)
	})

	t.Run("it skips handlers that are disabled by their configuration", func(t *testing.T) {
		fx := newEngineFixture()
		buf := &fact.Buffer{}
		err := fx.engine.Tick(
			context.Background(),
			WithObserver(buf),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<disabled-projection>")
		xtesting.ExpectContains[fact.Fact](
			t,

			"expected TickSkipped fact",
			buf.Facts(),
			fact.TickSkipped{
				Handler: h,
				Reason:  fact.IndividualHandlerDisabledByConfiguration,
			},
		)
	})

	t.Run("it skips handlers that are disabled by their configuration, even if they are explicitly enabled by type", func(t *testing.T) {
		fx := newEngineFixture()
		buf := &fact.Buffer{}
		err := fx.engine.Tick(
			context.Background(),
			WithObserver(buf),
			EnableProjections(true),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<disabled-projection>")
		xtesting.ExpectContains[fact.Fact](
			t,

			"expected TickSkipped fact",
			buf.Facts(),
			fact.TickSkipped{
				Handler: h,
				Reason:  fact.IndividualHandlerDisabledByConfiguration,
			},
		)
	})

	t.Run("it does not skip handlers that are enabled by name, even if they are disabled by their configuration", func(t *testing.T) {
		fx := newEngineFixture()
		buf := &fact.Buffer{}
		err := fx.engine.Tick(
			context.Background(),
			WithObserver(buf),
			EnableHandler("<disabled-projection>", true),
		)
		if err != nil {
			t.Fatal(err)
		}

		h, _ := fx.cfg.HandlerByName("<disabled-projection>")
		xtesting.ExpectContains[fact.Fact](
			t,

			"expected TickBegun fact",
			buf.Facts(),
			fact.TickBegun{
				Handler: h,
			},
		)
	})

	t.Run("it always returns context errors even if other errors occur", func(t *testing.T) {
		fx := newEngineFixture()
		ctx, cancel := context.WithCancel(context.Background())

		fx.projection.CompactFunc = func(context.Context, dogma.ProjectionCompactScope) error {
			cancel()
			return errors.New("<error>")
		}

		err := fx.engine.Tick(ctx)
		xtesting.Expect(t, "unexpected error", err, context.Canceled)
	})

	t.Run("it adds handler details to controller errors", func(t *testing.T) {
		fx := newEngineFixture()
		fx.projection.CompactFunc = func(context.Context, dogma.ProjectionCompactScope) error {
			return errors.New("<error>")
		}

		err := fx.engine.Tick(context.Background())
		if err == nil || err.Error() != "<projection> projection: <error>" {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
