package aggregate_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/dogmatiq/dogma"
	"github.com/dogmatiq/enginekit/config"
	"github.com/dogmatiq/enginekit/config/runtimeconfig"
	"github.com/dogmatiq/enginekit/enginetest/stubs"
	"github.com/dogmatiq/testkit/engine/internal/aggregate"
	"github.com/dogmatiq/testkit/engine/internal/panicx"
	"github.com/dogmatiq/testkit/envelope"
	"github.com/dogmatiq/testkit/fact"
	"github.com/dogmatiq/testkit/internal/x/xtesting"
)

func TestControllerHandlerConfig(t *testing.T) {
	f := newControllerTestFixture()

	if got := f.ctrl.HandlerConfig(); got != f.cfg {
		t.Fatalf("unexpected handler config: got %p, want %p", got, f.cfg)
	}
}

func TestControllerNextDeadline(t *testing.T) {
	f := newControllerTestFixture()

	if _, ok := f.ctrl.NextDeadline(); ok {
		t.Fatal("expected no pending deadlines")
	}
}

func TestControllerTick(t *testing.T) {
	t.Run("returns no envelopes", func(t *testing.T) {
		f := newControllerTestFixture()

		envelopes, err := f.ctrl.Tick(
			context.Background(),
			fact.Ignore,
			time.Now(),
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.Expect(t, "unexpected envelopes", envelopes, []*envelope.Envelope(nil))
	})

	t.Run("records no facts", func(t *testing.T) {
		f := newControllerTestFixture()
		buf := &fact.Buffer{}

		_, err := f.ctrl.Tick(
			context.Background(),
			buf,
			time.Now(),
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.Expect(t, "unexpected facts", buf.Facts(), []fact.Fact(nil))
	})
}

func TestControllerHandle(t *testing.T) {
	t.Run("forwards the message to the handler", func(t *testing.T) {
		f := newControllerTestFixture()
		called := false

		f.handler.HandleCommandFunc = func(
			_ *stubs.AggregateRootStub,
			_ dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			m dogma.Command,
		) {
			called = true
			xtesting.Expect(t, "unexpected message", m, stubs.CommandA1)
		}

		_, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.Expect(t, "expected handler to be called", called, true)
	})

	t.Run("returns the recorded events", func(t *testing.T) {
		f := newControllerTestFixture()

		f.handler.HandleCommandFunc = func(
			_ *stubs.AggregateRootStub,
			s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			s.RecordEvent(stubs.EventA1)
			s.RecordEvent(stubs.EventA2)
		}

		now := time.Now()
		events, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			now,
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.Expect(
			t,
			"unexpected events",
			events,
			[]*envelope.Envelope{
				f.command.NewEvent(
					uuid.Nil(),
					stubs.EventA1,
					now,
					envelope.Origin{
						Handler:     f.cfg,
						HandlerType: config.AggregateHandlerType,
						InstanceID:  "<instance-A1>",
					},
					uuid.MustParse("78e27a08-0ae8-52cf-8f46-79e448ed5bf6"),
					0,
				),
				f.command.NewEvent(
					uuid.Nil(),
					stubs.EventA2,
					now,
					envelope.Origin{
						Handler:     f.cfg,
						HandlerType: config.AggregateHandlerType,
						InstanceID:  "<instance-A1>",
					},
					uuid.MustParse("78e27a08-0ae8-52cf-8f46-79e448ed5bf6"),
					1,
				),
			},
			xtesting.IgnoreMessageID,
		)
	})

	t.Run("panics when the handler routes to an empty instance ID", func(t *testing.T) {
		f := newControllerTestFixture()
		f.handler.RouteCommandToInstanceFunc = func(dogma.Command) string {
			return ""
		}

		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedBehavior) {
			xtesting.Expect(t, "unexpected handler", x.Handler, f.cfg)
			xtesting.Expect(t, "unexpected interface", x.Interface, "AggregateMessageHandler")
			xtesting.Expect(t, "unexpected method", x.Method, "RouteCommandToInstance")
			xtesting.Expect(t, "unexpected implementation", x.Implementation, f.cfg.Implementation())
			xtesting.Expect(t, "unexpected message", x.Message, f.command.Message)
			xtesting.Expect(
				t,
				"unexpected description",
				x.Description,
				"routed a command of type *stubs.CommandStub[TypeA] to an empty ID",
			)
			xtesting.ExpectLocation(t, x.Location, "/stubs/aggregate.go")
		})
	})

	t.Run("records AggregateInstanceNotFound when the instance does not exist", func(t *testing.T) {
		f := newControllerTestFixture()
		buf := &fact.Buffer{}

		_, err := f.ctrl.Handle(
			context.Background(),
			buf,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.ExpectContains[fact.Fact](
			t,
			"expected AggregateInstanceNotFound fact",
			buf.Facts(),
			fact.AggregateInstanceNotFound{
				Handler:    f.cfg,
				InstanceID: "<instance-A1>",
				Envelope:   f.command,
			},
		)
	})

	t.Run("does not persist the instance when no events are recorded", func(t *testing.T) {
		f := newControllerTestFixture()

		// First command records no events.
		_, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		// Second command to the same instance should still get NotFound.
		buf := &fact.Buffer{}
		_, err = f.ctrl.Handle(
			context.Background(),
			buf,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		if _, ok := findFact[fact.AggregateInstanceNotFound](buf.Facts()); !ok {
			t.Fatal("expected AggregateInstanceNotFound fact")
		}
	})

	t.Run("passes a new aggregate root when the instance does not exist", func(t *testing.T) {
		f := newControllerTestFixture()
		called := false

		f.handler.HandleCommandFunc = func(
			r *stubs.AggregateRootStub,
			_ dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			called = true
			xtesting.Expect(t, "unexpected aggregate root", r, &stubs.AggregateRootStub{})
		}

		_, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.Expect(t, "expected handler to be called", called, true)
	})

	t.Run("panics if New returns nil when the instance does not exist", func(t *testing.T) {
		f := newControllerTestFixture()
		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return nil
		}

		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedBehavior) {
			xtesting.Expect(t, "unexpected handler", x.Handler, f.cfg)
			xtesting.Expect(t, "unexpected interface", x.Interface, "AggregateMessageHandler")
			xtesting.Expect(t, "unexpected method", x.Method, "New")
			xtesting.Expect(t, "unexpected implementation", x.Implementation, f.cfg.Implementation())
			xtesting.Expect(t, "unexpected message", x.Message, f.command.Message)
			xtesting.Expect(t, "unexpected description", x.Description, "returned a nil aggregate root")
			xtesting.ExpectLocation(t, x.Location, "/stubs/aggregate.go")
		})
	})

	t.Run("panics if New returns nil when the instance exists", func(t *testing.T) {
		f := newControllerTestFixture()
		seedControllerInstance(t, f)

		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return nil
		}

		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedBehavior) {
			xtesting.Expect(t, "unexpected handler", x.Handler, f.cfg)
			xtesting.Expect(t, "unexpected interface", x.Interface, "AggregateMessageHandler")
			xtesting.Expect(t, "unexpected method", x.Method, "New")
			xtesting.Expect(t, "unexpected implementation", x.Implementation, f.cfg.Implementation())
			xtesting.Expect(t, "unexpected message", x.Message, f.command.Message)
			xtesting.Expect(t, "unexpected description", x.Description, "returned a nil aggregate root")
			xtesting.ExpectLocation(t, x.Location, "/stubs/aggregate.go")
		})
	})

	t.Run("records AggregateInstanceLoaded when the instance exists", func(t *testing.T) {
		f := newControllerTestFixture()
		seedControllerInstance(t, f)

		buf := &fact.Buffer{}
		_, err := f.ctrl.Handle(
			context.Background(),
			buf,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.ExpectContains[fact.Fact](
			t,
			"expected AggregateInstanceLoaded fact",
			buf.Facts(),
			fact.AggregateInstanceLoaded{
				Handler:    f.cfg,
				InstanceID: "<instance-A1>",
				Root: &stubs.AggregateRootStub{
					AppliedEvents: []dogma.Event{stubs.EventA1},
				},
				Envelope:       f.command,
				SnapshotOffset: 1,
			},
		)
	})

	t.Run("passes an aggregate root with historical events applied when the instance exists", func(t *testing.T) {
		f := newControllerTestFixture()
		seedControllerInstance(t, f)
		called := false

		f.handler.HandleCommandFunc = func(
			r *stubs.AggregateRootStub,
			_ dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			called = true
			xtesting.Expect(
				t,
				"unexpected aggregate root",
				r,
				&stubs.AggregateRootStub{
					AppliedEvents: []dogma.Event{stubs.EventA1},
				},
			)
		}

		_, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		xtesting.Expect(t, "expected handler to be called", called, true)
	})

	t.Run("provides more context to UnexpectedMessage panics from RouteCommandToInstance", func(t *testing.T) {
		f := newControllerTestFixture()
		f.handler.RouteCommandToInstanceFunc = func(dogma.Command) string {
			panic(dogma.UnexpectedMessage)
		}

		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedMessage) {
			xtesting.Expect(t, "unexpected handler", x.Handler, f.cfg)
			xtesting.Expect(t, "unexpected interface", x.Interface, "AggregateMessageHandler")
			xtesting.Expect(t, "unexpected method", x.Method, "RouteCommandToInstance")
			xtesting.Expect(t, "unexpected message", x.Message, f.command.Message)
		})
	})

	t.Run("provides more context to UnexpectedMessage panics from HandleCommand", func(t *testing.T) {
		f := newControllerTestFixture()
		f.handler.HandleCommandFunc = func(
			*stubs.AggregateRootStub,
			dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			dogma.Command,
		) {
			panic(dogma.UnexpectedMessage)
		}

		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedMessage) {
			xtesting.Expect(t, "unexpected handler", x.Handler, f.cfg)
			xtesting.Expect(t, "unexpected interface", x.Interface, "AggregateMessageHandler")
			xtesting.Expect(t, "unexpected method", x.Method, "HandleCommand")
			xtesting.Expect(t, "unexpected message", x.Message, f.command.Message)
		})
	})

	t.Run("provides more context to UnexpectedMessage panics from ApplyEvent when called with new events", func(t *testing.T) {
		f := newControllerTestFixture()
		f.handler.HandleCommandFunc = func(
			_ *stubs.AggregateRootStub,
			s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			s.RecordEvent(stubs.EventA1)
		}

		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				ApplyEventFunc: func(dogma.Event) {
					panic(dogma.UnexpectedMessage)
				},
			}
		}

		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedMessage) {
			xtesting.Expect(t, "unexpected handler", x.Handler, f.cfg)
			xtesting.Expect(t, "unexpected interface", x.Interface, "AggregateRoot")
			xtesting.Expect(t, "unexpected method", x.Method, "ApplyEvent")
			xtesting.Expect(t, "unexpected message", x.Message, stubs.EventA1)
		})
	})

	t.Run("provides more context to UnexpectedMessage panics from ApplyEvent when called with historical events", func(t *testing.T) {
		f := newControllerTestFixture()

		// Prevent snapshot so that historical events are replayed.
		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				MarshalBinaryFunc: func() ([]byte, error) {
					return nil, dogma.ErrNotSupported
				},
			}
		}

		seedControllerInstance(t, f)

		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				ApplyEventFunc: func(dogma.Event) {
					panic(dogma.UnexpectedMessage)
				},
			}
		}

		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedMessage) {
			xtesting.Expect(t, "unexpected handler", x.Handler, f.cfg)
			xtesting.Expect(t, "unexpected interface", x.Interface, "AggregateRoot")
			xtesting.Expect(t, "unexpected method", x.Method, "ApplyEvent")
			xtesting.Expect(t, "unexpected message", x.Message, stubs.EventA1)
		})
	})

	t.Run("panics if MarshalBinary fails with a non-ErrNotSupported error", func(t *testing.T) {
		f := newControllerTestFixture()
		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				MarshalBinaryFunc: func() ([]byte, error) {
					return nil, errors.New("<marshal error>")
				},
			}
		}
		f.handler.HandleCommandFunc = func(
			_ *stubs.AggregateRootStub,
			s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			s.RecordEvent(stubs.EventA1)
		}

		xtesting.ExpectPanic(
			t,
			"the '<name>' aggregate message handler behaved unexpectedly in *stubs.AggregateRootStub.MarshalBinary(): unable to marshal the aggregate root: <marshal error>",
			func() {
				_, _ = f.ctrl.Handle(
					context.Background(),
					fact.Ignore,
					time.Now(),
					f.command,
				)
			},
		)
	})

	t.Run("does not panic if MarshalBinary returns ErrNotSupported", func(t *testing.T) {
		f := newControllerTestFixture()
		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				MarshalBinaryFunc: func() ([]byte, error) {
					return nil, dogma.ErrNotSupported
				},
			}
		}
		f.handler.HandleCommandFunc = func(
			_ *stubs.AggregateRootStub,
			s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			s.RecordEvent(stubs.EventA1)
		}

		_, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("panics if UnmarshalBinary fails when loading a snapshot", func(t *testing.T) {
		f := newControllerTestFixture()
		seedControllerInstance(t, f)

		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				UnmarshalBinaryFunc: func([]byte) error {
					return errors.New("<unmarshal error>")
				},
			}
		}

		xtesting.ExpectPanic(
			t,
			"the '<name>' aggregate message handler behaved unexpectedly in *stubs.AggregateRootStub.UnmarshalBinary(): unable to unmarshal the aggregate root: <unmarshal error>",
			func() {
				_, _ = f.ctrl.Handle(
					context.Background(),
					fact.Ignore,
					time.Now(),
					f.command,
				)
			},
		)
	})

	t.Run("calls UnmarshalBinary when MarshalBinary returns empty data", func(t *testing.T) {
		cases := []struct {
			Name string
			Data []byte
		}{
			{"nil", nil},
			{"empty slice", []byte{}},
		}

		for _, c := range cases {
			t.Run(c.Name, func(t *testing.T) {
				f := newControllerTestFixture()

				f.handler.NewFunc = func() *stubs.AggregateRootStub {
					return &stubs.AggregateRootStub{
						MarshalBinaryFunc: func() ([]byte, error) {
							return c.Data, nil
						},
					}
				}
				f.handler.HandleCommandFunc = func(
					_ *stubs.AggregateRootStub,
					s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
					_ dogma.Command,
				) {
					s.RecordEvent(stubs.EventA1)
				}

				_, err := f.ctrl.Handle(
					context.Background(),
					fact.Ignore,
					time.Now(),
					f.command,
				)
				if err != nil {
					t.Fatal(err)
				}

				called := false
				f.handler.NewFunc = func() *stubs.AggregateRootStub {
					r := &stubs.AggregateRootStub{}
					r.UnmarshalBinaryFunc = func([]byte) error {
						called = true
						// Populate AppliedEvents to match what event replay
						// would produce, otherwise the controller detects a
						// mismatch between the snapshot-based and event-based
						// root states.
						r.AppliedEvents = []dogma.Event{stubs.EventA1}
						return nil
					}
					return r
				}

				_, err = f.ctrl.Handle(
					context.Background(),
					fact.Ignore,
					time.Now(),
					f.command,
				)
				if err != nil {
					t.Fatal(err)
				}

				xtesting.Expect(t, "expected UnmarshalBinary to be called", called, true)
			})
		}
	})
}

func TestControllerReset(t *testing.T) {
	f := newControllerTestFixture()
	seedControllerInstance(t, f)
	f.ctrl.Reset()

	buf := &fact.Buffer{}
	_, err := f.ctrl.Handle(
		context.Background(),
		buf,
		time.Now(),
		f.command,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := findFact[fact.AggregateInstanceLoaded](buf.Facts()); ok {
		t.Fatal("did not expect AggregateInstanceLoaded fact after reset")
	}
}

type controllerTestFixture struct {
	handler *stubs.AggregateMessageHandlerStub[*stubs.AggregateRootStub]
	cfg     *config.Aggregate
	ctrl    *aggregate.Controller
	command *envelope.Envelope
}

func newControllerTestFixture() *controllerTestFixture {
	f := &controllerTestFixture{
		command: envelope.NewCommand(
			uuid.MustParse("3c9e6a1f-8b2d-4f57-a0e4-6d1b9c3f2e85"),
			stubs.CommandA1,
			time.Now(),
		),
	}

	f.handler = &stubs.AggregateMessageHandlerStub[*stubs.AggregateRootStub]{
		ConfigureFunc: func(c dogma.AggregateConfigurer) {
			c.Identity("<name>", "e8fd6bd4-c3a3-4eb4-bf0f-56862a123229")
			c.Routes(
				dogma.HandlesCommand[*stubs.CommandStub[stubs.TypeA]](),
				dogma.RecordsEvent[*stubs.EventStub[stubs.TypeA]](),
			)
		},
		RouteCommandToInstanceFunc: func(m dogma.Command) string {
			switch x := m.(type) {
			case *stubs.CommandStub[stubs.TypeA]:
				return fmt.Sprintf("<instance-%s>", x.Content)
			default:
				panic(dogma.UnexpectedMessage)
			}
		},
	}

	f.cfg = runtimeconfig.FromAggregate(f.handler)
	f.ctrl = &aggregate.Controller{
		Config: f.cfg,
	}

	return f
}

func seedControllerInstance(t *testing.T, f *controllerTestFixture) {
	t.Helper()

	f.handler.HandleCommandFunc = func(
		_ *stubs.AggregateRootStub,
		s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
		_ dogma.Command,
	) {
		s.RecordEvent(stubs.EventA1)
	}

	_, err := f.ctrl.Handle(
		context.Background(),
		fact.Ignore,
		time.Now(),
		f.command,
	)
	if err != nil {
		t.Fatal(err)
	}

	f.handler.HandleCommandFunc = nil
}

func findFact[T any](facts []fact.Fact) (T, bool) {
	var zero T

	for _, f := range facts {
		x, ok := f.(T)
		if ok {
			return x, true
		}
	}

	return zero, false
}

func TestSnapshotDivergence(t *testing.T) {
	t.Run("panics if aggregate root state built from snapshot differs from events", func(t *testing.T) {
		f := newControllerTestFixture()

		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				UnmarshalBinaryFunc: func([]byte) error {
					// Deliberately does not restore the state that
					// MarshalBinary produced. The shadow root will have
					// events applied, but the snapshot-based root will be
					// empty, causing divergence.
					return nil
				},
			}
		}

		f.cfg = runtimeconfig.FromAggregate(f.handler)
		f.ctrl = &aggregate.Controller{
			Config: f.cfg,
		}

		// Seed an instance that records an event, triggering a snapshot.
		f.handler.HandleCommandFunc = func(
			_ *stubs.AggregateRootStub,
			s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			s.RecordEvent(stubs.EventA1)
		}

		_, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		// Send another command to the same instance. This time the
		// controller loads the snapshot via UnmarshalBinary (which is
		// broken) and compares against the event-replayed shadow root.
		xtesting.ExpectPanicMatching(t, func() {
			_, _ = f.ctrl.Handle(
				context.Background(),
				fact.Ignore,
				time.Now(),
				f.command,
			)
		}, func(x panicx.UnexpectedBehavior) {
			xtesting.Expect(
				t,
				"unexpected panic description",
				x.Description,
				"aggregate root state differs when built from events versus snapshot",
			)
			xtesting.Expect(
				t,
				"unexpected panic interface",
				x.Interface,
				"AggregateRoot",
			)
			xtesting.Expect(
				t,
				"unexpected panic method",
				x.Method,
				"UnmarshalBinary",
			)
		})
	})
}

func TestStaleSnapshot(t *testing.T) {
	t.Run("replays events after the snapshot offset when snapshot is stale", func(t *testing.T) {
		f := newControllerTestFixture()

		// First command: records an event. Default MarshalBinary serializes
		// the root (with one applied event), creating a valid snapshot at
		// offset 1.
		f.handler.HandleCommandFunc = func(
			_ *stubs.AggregateRootStub,
			s dogma.AggregateCommandScope[*stubs.AggregateRootStub],
			_ dogma.Command,
		) {
			s.RecordEvent(stubs.EventA1)
		}

		_, err := f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		// Now override NewFunc to return roots whose MarshalBinary returns
		// ErrNotSupported. This means the second command's snapshot attempt
		// fails, leaving the snapshot stale at offset 1 while history grows
		// to 2 events.
		f.handler.NewFunc = func() *stubs.AggregateRootStub {
			return &stubs.AggregateRootStub{
				MarshalBinaryFunc: func() ([]byte, error) {
					return nil, dogma.ErrNotSupported
				},
			}
		}
		f.cfg = runtimeconfig.FromAggregate(f.handler)
		f.ctrl.Config = f.cfg

		// Second command: records another event. MarshalBinary returns
		// ErrNotSupported, so snapshotOffset stays at 1 while history
		// grows to 2.
		_, err = f.ctrl.Handle(
			context.Background(),
			fact.Ignore,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		// Third command: instanceByID loads the snapshot (offset 1) via
		// UnmarshalBinary, then replays inst.history[1:] (the second
		// event) via ApplyEvent. This exercises the previously-uncovered
		// "replay events after snapshot offset" path.
		buf := &fact.Buffer{}
		_, err = f.ctrl.Handle(
			context.Background(),
			buf,
			time.Now(),
			f.command,
		)
		if err != nil {
			t.Fatal(err)
		}

		var found bool
		for _, f := range buf.Facts() {
			loaded, ok := f.(fact.AggregateInstanceLoaded)
			if !ok {
				continue
			}
			found = true
			xtesting.Expect(t, "unexpected snapshot offset", loaded.SnapshotOffset, 1)
		}
		if !found {
			t.Fatal("expected AggregateInstanceLoaded fact")
		}
	})
}
