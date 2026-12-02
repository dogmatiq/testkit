package process

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/dogmatiq/dogma"
	"github.com/dogmatiq/enginekit/config"
	"github.com/dogmatiq/enginekit/message"
	"github.com/dogmatiq/testkit/engine/internal/panicx"
	"github.com/dogmatiq/testkit/envelope"
	"github.com/dogmatiq/testkit/fact"
	"github.com/dogmatiq/testkit/internal/x/xreflect"
	"github.com/dogmatiq/testkit/location"
)

type instance struct {
	// begun is true if the process instance has begun, which happens the first
	// time that the handler mutates the process root, executes a command or
	// schedules a deadline for the instance.
	begun bool

	// mutated is true if the process root has been mutated at least once.
	mutated bool

	// data is the serialized process root state, populated by MarshalBinary()
	// after a call to the handler that mutates the root. nil/empty is valid.
	data []byte

	// ended is true if the process instance has been ended.
	ended bool
}

// Controller is an implementation of engine.Controller for
// dogma.ProcessMessageHandler implementations.
type Controller struct {
	Config *config.Process

	instances map[string]*instance
	deadlines []*envelope.Envelope
}

// HandlerConfig returns the config of the handler that is managed by this
// controller.
func (c *Controller) HandlerConfig() config.Handler {
	return c.Config
}

// Tick returns the deadline messages that are ready to be handled.
func (c *Controller) Tick(
	_ context.Context,
	_ fact.Observer,
	now time.Time,
) ([]*envelope.Envelope, error) {
	var i int

	// find the index of the first deadline that is AFTER now
	for _, env := range c.deadlines {
		if env.ScheduledFor.After(now) {
			break
		}

		i++
	}

	// anything up to that index is ready to be executed
	ready := c.deadlines[:i]

	// anything else is still pending
	c.deadlines = c.deadlines[i:]

	return ready, nil
}

// NextDeadline returns the time at which the earliest pending deadline is
// scheduled.
func (c *Controller) NextDeadline() (time.Time, bool) {
	if len(c.deadlines) == 0 {
		return time.Time{}, false
	}

	return c.deadlines[0].ScheduledFor, true
}

// Handle handles a message.
func (c *Controller) Handle(
	ctx context.Context,
	obs fact.Observer,
	now time.Time,
	env *envelope.Envelope,
) ([]*envelope.Envelope, error) {
	mt := message.TypeOf(env.Message)

	if !c.Config.RouteSet().DirectionOf(mt).Has(config.InboundDirection) {
		panic(fmt.Sprintf("%s does not handle %s messages", c.Config.Identity(), mt))
	}

	id, ok, err := c.route(ctx, obs, env)
	if !ok || err != nil {
		return nil, err
	}

	inst, root, shadowRoot := c.instanceByID(obs, env, id)

	s := &scope{
		instanceID: id,
		instance:   inst,
		root:       root,
		shadowRoot: shadowRoot,
		config:     c.Config,
		handleMethod: message.MapByKindOf(
			env.Message,
			nil,
			func(dogma.Event) string { return "HandleEvent" },
			func(dogma.Deadline) string { return "HandleDeadline" },
		),
		observer: obs,
		now:      now,
		env:      env,
	}

	err = c.handle(ctx, s)

	s.guardAgainstDirectMutation("", location.Location{})

	if err != nil {
		return nil, err
	}

	if inst.ended {
		c.cancelDeadlines(id)
		return s.commands, nil
	}

	if s.mutated {
		data, err := s.root.MarshalBinary()
		if err != nil {
			panic(panicx.UnexpectedBehavior{
				Handler:        c.Config,
				Interface:      "ProcessRoot",
				Method:         "MarshalBinary",
				Implementation: s.root,
				Message:        env.Message,
				Description:    fmt.Sprintf("unable to marshal the process root: %s", err),
				Location:       location.OfMethod(s.root, "MarshalBinary"),
			})
		}
		inst.mutated = true
		inst.data = data
	}

	c.scheduleDeadlines(s)
	return append(s.commands, s.ready...), nil
}

func (c *Controller) instanceByID(
	obs fact.Observer,
	env *envelope.Envelope,
	id string,
) (inst *instance, root, shadowRoot dogma.ProcessRoot) {
	root = c.Config.Source.Get().New()
	shadowRoot = c.Config.Source.Get().New()

	if xreflect.IsNil(root) || xreflect.IsNil(shadowRoot) {
		panic(panicx.UnexpectedBehavior{
			Handler:        c.Config,
			Interface:      "ProcessMessageHandler",
			Method:         "New",
			Implementation: c.Config.Implementation(),
			Message:        env.Message,
			Description:    "returned a nil process root",
			Location:       location.OfMethod(c.Config.Implementation(), "New"),
		})
	}

	inst, ok := c.instances[id]
	if !ok {
		if c.instances == nil {
			c.instances = map[string]*instance{}
		}

		inst = &instance{}
		c.instances[id] = inst
	}

	if !inst.begun {
		obs.Notify(fact.ProcessInstanceNotFound{
			Handler:    c.Config,
			InstanceID: id,
			Envelope:   env,
		})

		return inst, root, shadowRoot
	}

	if inst.mutated {
		if err := root.UnmarshalBinary(inst.data); err != nil {
			panic(panicx.UnexpectedBehavior{
				Handler:        c.Config,
				Interface:      "ProcessRoot",
				Method:         "UnmarshalBinary",
				Implementation: root,
				Message:        env.Message,
				Description:    fmt.Sprintf("unable to unmarshal the process root: %s", err),
				Location:       location.OfMethod(root, "UnmarshalBinary"),
			})
		}

		if err := shadowRoot.UnmarshalBinary(inst.data); err != nil {
			panic(panicx.UnexpectedBehavior{
				Handler:        c.Config,
				Interface:      "ProcessRoot",
				Method:         "UnmarshalBinary",
				Implementation: shadowRoot,
				Message:        env.Message,
				Description:    fmt.Sprintf("unable to unmarshal the process root: %s", err),
				Location:       location.OfMethod(shadowRoot, "UnmarshalBinary"),
			})
		}
	}

	obs.Notify(fact.ProcessInstanceLoaded{
		Handler:    c.Config,
		InstanceID: id,
		Root:       root,
		Envelope:   env,
	})

	return inst, root, shadowRoot
}

// Reset clears the state of the controller.
func (c *Controller) Reset() {
	c.instances = nil
	c.deadlines = nil
}

// route returns the ID of the instance that a message should be routed to.
func (c *Controller) route(
	ctx context.Context,
	obs fact.Observer,
	env *envelope.Envelope,
) (id string, ok bool, err error) {
	message.SwitchByKindOf(
		env.Message,
		nil,
		func(m dogma.Event) { id, ok, err = c.routeEvent(ctx, obs, env, m) },
		func(_ dogma.Deadline) { id, ok, err = c.routeDeadline(ctx, obs, env) },
	)
	return id, ok, err
}

func (c *Controller) routeEvent(
	ctx context.Context,
	obs fact.Observer,
	env *envelope.Envelope,
	m dogma.Event,
) (string, bool, error) {
	handler := c.Config.Source.Get()

	var (
		id  string
		ok  bool
		err error
	)
	panicx.EnrichUnexpectedMessage(
		c.Config,
		"ProcessMessageHandler",
		"RouteEventToInstance",
		c.Config.Implementation(),
		m,
		func() {
			id, ok, err = handler.RouteEventToInstance(ctx, m)
		},
	)

	if err != nil {
		return "", false, err
	}

	if !ok {
		obs.Notify(fact.ProcessEventIgnored{
			Handler:  c.Config,
			Envelope: env,
		})

		return "", false, nil
	}

	if id == "" {
		panic(panicx.UnexpectedBehavior{
			Handler:        c.Config,
			Interface:      "ProcessMessageHandler",
			Method:         "RouteEventToInstance",
			Implementation: c.Config.Implementation(),
			Message:        m,
			Description:    fmt.Sprintf("routed an event of type %s to an empty ID", message.TypeOf(m)),
			Location:       location.OfMethod(c.Config.Implementation(), "RouteEventToInstance"),
		})
	}

	if inst, ok := c.instances[id]; ok && inst.ended {
		obs.Notify(fact.ProcessEventRoutedToEndedInstance{
			Handler:    c.Config,
			InstanceID: id,
			Envelope:   env,
		})

		return "", false, nil
	}

	return id, true, nil
}

func (c *Controller) routeDeadline(
	_ context.Context,
	obs fact.Observer,
	env *envelope.Envelope,
) (string, bool, error) {
	if inst, ok := c.instances[env.Origin.InstanceID]; ok {
		if !inst.ended {
			return env.Origin.InstanceID, true, nil
		}
	}

	obs.Notify(fact.ProcessDeadlineRoutedToEndedInstance{
		Handler:    c.Config,
		InstanceID: env.Origin.InstanceID,
		Envelope:   env,
	})

	return "", false, nil
}

// handle calls the appropriate method on the handler based on the message kind.
func (c *Controller) handle(ctx context.Context, s *scope) error {
	var err error
	panicx.EnrichUnexpectedMessage(
		c.Config,
		"ProcessMessageHandler",
		s.handleMethod,
		c.Config.Implementation(),
		s.env.Message,
		func() {
			switch m := s.env.Message.(type) {
			case dogma.Event:
				err = c.Config.Source.Get().HandleEvent(
					ctx,
					s.root,
					s,
					m,
				)
			case dogma.Deadline:
				err = c.Config.Source.Get().HandleDeadline(
					ctx,
					s.root,
					s,
					m,
				)
			}
		},
	)

	return err
}

// scheduleDeadlines enqueues pending deadlines from the given scope.
func (c *Controller) scheduleDeadlines(s *scope) {
	c.deadlines = append(c.deadlines, s.pending...)

	// Use a stable sort so that deadlines scheduled for the same time are
	// delivered in the order they were scheduled.
	sort.SliceStable(
		c.deadlines,
		func(i, j int) bool {
			ti := c.deadlines[i].ScheduledFor
			tj := c.deadlines[j].ScheduledFor
			return ti.Before(tj)
		},
	)
}

// cancelDeadlines removes an instance's deadlines.
func (c *Controller) cancelDeadlines(id string) {
	c.deadlines = slices.DeleteFunc(
		c.deadlines,
		func(env *envelope.Envelope) bool {
			return env.Origin.InstanceID == id
		},
	)
}
