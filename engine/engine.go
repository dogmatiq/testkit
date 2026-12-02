package engine

import (
	"context"
	"fmt"
	"sync"
	"time"
	"uuid"

	"github.com/dogmatiq/dogma"
	"github.com/dogmatiq/enginekit/config"
	"github.com/dogmatiq/enginekit/message"
	"github.com/dogmatiq/testkit/envelope"
	"github.com/dogmatiq/testkit/fact"
	"github.com/dogmatiq/testkit/internal/inflect"
	"github.com/dogmatiq/testkit/internal/validation"
	"go.uber.org/multierr"
)

// Engine is an in-memory Dogma engine that is used to execute tests.
type Engine struct {
	// The controllers and routes maps are static and may be read without
	// acquiring the mutex, but m must be held to call any method on a
	// controller, to call a resetter, or to read or write idempotencyKeys.
	m               sync.Mutex
	controllers     map[string]controller
	routes          map[message.Type][]controller
	resetters       []func()
	idempotencyKeys map[string]struct{}
}

// New returns a new engine that uses the given app configuration.
func New(
	app *config.Application,
	options ...Option,
) (_ *Engine, err error) {
	opts := newEngineOptions(options)

	e := &Engine{
		controllers:     map[string]controller{},
		routes:          map[message.Type][]controller{},
		resetters:       opts.resetters,
		idempotencyKeys: map[string]struct{}{},
	}

	registerControllers(e, opts, app)

	return e, nil
}

// MustNew returns a new engine that uses the given app configuration, or panics
// if unable to do so.
func MustNew(app *config.Application, options ...Option) *Engine {
	e, err := New(app, options...)
	if err != nil {
		panic(err)
	}

	return e
}

// Reset clears the engine's state, such as aggregate and process roots.
func (e *Engine) Reset() {
	e.m.Lock()
	defer e.m.Unlock()

	clear(e.idempotencyKeys)

	for _, c := range e.controllers {
		c.Reset()
	}

	for _, fn := range e.resetters {
		fn()
	}
}

// Tick performs one "tick" of the engine.
//
// This allows external control of time-based features of the engine. now is the
// time that the engine should treat as the current time.
func (e *Engine) Tick(
	ctx context.Context,
	options ...OperationOption,
) error {
	oo := newOperationOptions(e, options)

	oo.observers.Notify(
		fact.TickCycleBegun{
			EngineTime:          oo.now,
			EnabledHandlerTypes: oo.enabledHandlerTypes,
			EnabledHandlers:     oo.enabledHandlers,
		},
	)

	e.m.Lock()
	defer e.m.Unlock()
	err := e.tick(ctx, oo)

	oo.observers.Notify(
		fact.TickCycleCompleted{
			Error:               err,
			EnabledHandlerTypes: oo.enabledHandlerTypes,
			EnabledHandlers:     oo.enabledHandlers,
		},
	)

	return err
}

// NextDeadline returns the time at which the earliest pending deadline is
// scheduled.
//
// Only deadlines belonging to handlers that are enabled by the given options
// are considered. ok is false if there are no such deadlines.
func (e *Engine) NextDeadline(
	options ...OperationOption,
) (t time.Time, ok bool) {
	oo := newOperationOptions(e, options)

	e.m.Lock()
	defer e.m.Unlock()

	for _, c := range e.controllers {
		if skip, _ := e.skipHandler(c.HandlerConfig(), oo); skip {
			continue
		}

		if next, has := c.NextDeadline(); has {
			if !ok || next.Before(t) {
				t, ok = next, true
			}
		}
	}

	return t, ok
}

func (e *Engine) tick(
	ctx context.Context,
	oo *operationOptions,
) error {
	var (
		err   error
		queue []*envelope.Envelope
	)

	for _, c := range e.controllers {
		if skip, reason := e.skipHandler(c.HandlerConfig(), oo); skip {
			oo.observers.Notify(
				fact.TickSkipped{
					Handler: c.HandlerConfig(),
					Reason:  reason,
				},
			)

			continue
		}

		oo.observers.Notify(
			fact.TickBegun{
				Handler: c.HandlerConfig(),
			},
		)

		envs, cerr := c.Tick(ctx, oo.observers, oo.now)
		queue = append(queue, envs...)

		if cerr != nil {
			err = multierr.Append(
				err,
				fmt.Errorf(
					"%s %s: %w",
					c.HandlerConfig().Identity().GetName(),
					c.HandlerConfig().HandlerType(),
					cerr,
				),
			)
		}

		oo.observers.Notify(
			fact.TickCompleted{
				Handler: c.HandlerConfig(),
				Error:   cerr,
			},
		)

		if e := ctx.Err(); e != nil {
			return e
		}
	}

	return multierr.Append(
		err,
		e.dispatch(
			ctx,
			oo,
			queue...,
		),
	)
}

// isProduced returns true if any handler has an outbound route for the given
// message type.
func (e *Engine) isProduced(mt message.Type) bool {
	for _, c := range e.controllers {
		if c.HandlerConfig().RouteSet().HasMessageType(mt) {
			return true
		}
	}

	return false
}

// Dispatch processes a [dogma.Command] or [dogma.Event].
//
// It returns an error if no handler has an inbound route for the message type.
//
// It panics if the message is a [dogma.Deadline], or is otherwise invalid.
func (e *Engine) Dispatch(
	ctx context.Context,
	m dogma.Message,
	options ...OperationOption,
) error {
	mt := message.TypeOf(m)
	id := uuid.NewV4()
	oo := newOperationOptions(e, options)

	env, err := message.MapByKindOfWithErr(
		m,
		func(m dogma.Command) (*envelope.Envelope, error) {
			return envelope.NewCommand(id, m, oo.now),
				m.Validate(validation.CommandValidationScope(true, oo.now))
		},
		func(m dogma.Event) (*envelope.Envelope, error) {
			// Each event that doesn't come from a handler is the only event in
			// its own stream.
			return envelope.NewEvent(id, m, oo.now, uuid.NewV4()),
				m.Validate(validation.EventValidationScope(true, oo.now))
		},
		nil,
	)
	if err != nil {
		panic(fmt.Sprintf("cannot dispatch invalid %s message: %s", mt, err))
	}

	if _, ok := e.routes[mt]; !ok {
		reason := fact.UnroutedMessageType
		err := inflect.Errorf(mt.Kind(), "no handlers within the application have routes for the %s <message>", mt)

		if e.isProduced(mt) {
			reason = fact.OutboundOnlyMessageType
			err = inflect.Errorf(mt.Kind(), "no handlers within the application have inbound routes for the %s <message>, it is only ever <produced>", mt)
		}

		oo.observers.Notify(
			fact.DispatchCycleSkipped{
				Envelope: env,
				Reason:   reason,
			},
		)

		return err
	}

	oo.observers.Notify(
		fact.DispatchCycleBegun{
			Envelope:            env,
			EngineTime:          oo.now,
			EnabledHandlerTypes: oo.enabledHandlerTypes,
			EnabledHandlers:     oo.enabledHandlers,
		},
	)

	e.m.Lock()
	defer e.m.Unlock()
	err = e.dispatchUnlessDuplicate(ctx, oo, env)

	oo.observers.Notify(
		fact.DispatchCycleCompleted{
			Envelope:            env,
			Error:               err,
			EnabledHandlerTypes: oo.enabledHandlerTypes,
			EnabledHandlers:     oo.enabledHandlers,
		},
	)

	return err
}

func (e *Engine) dispatchUnlessDuplicate(
	ctx context.Context,
	oo *operationOptions,
	env *envelope.Envelope,
) error {
	if oo.idempotencyKey == "" {
		return e.dispatch(ctx, oo, env)
	}

	if _, seen := e.idempotencyKeys[oo.idempotencyKey]; seen {
		oo.observers.Notify(fact.CommandDeduplicated{
			Envelope: env,
			Key:      oo.idempotencyKey,
		})

		return nil
	}

	e.idempotencyKeys[oo.idempotencyKey] = struct{}{}

	return e.dispatch(ctx, oo, env)
}

func (e *Engine) dispatch(
	ctx context.Context,
	oo *operationOptions,
	queue ...*envelope.Envelope,
) error {
	var err error

	for len(queue) > 0 {
		env := queue[0]
		queue = queue[1:]

		var controllers []controller

		mt := message.TypeOf(env.Message)

		if mt.Kind() == message.DeadlineKind {
			// always dispatch deadline messages back to their origin handler
			controllers = []controller{
				e.controllers[env.Origin.Handler.Identity().GetName()],
			}
		} else {
			controllers = e.routes[mt]
		}

		oo.observers.Notify(
			fact.DispatchBegun{
				Envelope: env,
			},
		)

		var derr error
		for _, c := range controllers {
			envs, cerr := e.handle(ctx, oo, env, c)
			queue = append(queue, envs...)

			if cerr != nil {
				derr = multierr.Append(
					derr,
					fmt.Errorf(
						"%s %s: %w",
						c.HandlerConfig().Identity().GetName(),
						c.HandlerConfig().HandlerType(),
						cerr,
					),
				)
			}
		}

		oo.observers.Notify(
			fact.DispatchCompleted{
				Envelope: env,
				Error:    derr,
			},
		)

		err = multierr.Append(err, derr)

		if e := ctx.Err(); e != nil {
			return e
		}
	}

	return err
}

func (e *Engine) handle(
	ctx context.Context,
	oo *operationOptions,
	env *envelope.Envelope,
	c controller,
) ([]*envelope.Envelope, error) {
	if skip, reason := e.skipHandler(c.HandlerConfig(), oo); skip {
		oo.observers.Notify(
			fact.HandlingSkipped{
				Handler:  c.HandlerConfig(),
				Envelope: env,
				Reason:   reason,
			},
		)

		return nil, nil
	}

	oo.observers.Notify(
		fact.HandlingBegun{
			Handler:  c.HandlerConfig(),
			Envelope: env,
		},
	)

	envs, err := c.Handle(ctx, oo.observers, oo.now, env)

	oo.observers.Notify(
		fact.HandlingCompleted{
			Handler:  c.HandlerConfig(),
			Envelope: env,
			Error:    err,
		},
	)

	return envs, err
}

// skipHandler returns true if a specific handler should be skipped during a
// call to Dispatch() or Tick().
func (e *Engine) skipHandler(
	h config.Handler,
	oo *operationOptions,
) (bool, fact.HandlerSkipReason) {
	if en, ok := oo.enabledHandlers[h.Identity().GetName()]; ok {
		return !en, fact.IndividualHandlerDisabled
	}

	if h.IsDisabled() {
		return true, fact.IndividualHandlerDisabledByConfiguration
	}

	en := oo.enabledHandlerTypes[h.HandlerType()]
	return !en, fact.HandlerTypeDisabled
}
