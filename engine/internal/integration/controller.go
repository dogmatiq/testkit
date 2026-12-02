package integration

import (
	"context"
	"fmt"
	"time"

	"github.com/dogmatiq/dogma"
	"github.com/dogmatiq/enginekit/config"
	"github.com/dogmatiq/enginekit/message"
	"github.com/dogmatiq/testkit/engine/internal/panicx"
	"github.com/dogmatiq/testkit/envelope"
	"github.com/dogmatiq/testkit/fact"
)

// Controller is an implementation of engine.Controller for
// dogma.IntegrationMessageHandler implementations.
type Controller struct {
	Config *config.Integration

	offset uint64
}

// HandlerConfig returns the config of the handler that is managed by this
// controller.
func (c *Controller) HandlerConfig() config.Handler {
	return c.Config
}

// Tick does nothing.
func (c *Controller) Tick(
	context.Context,
	fact.Observer,
	time.Time,
) ([]*envelope.Envelope, error) {
	return nil, nil
}

// NextDeadline always returns false, because integration handlers do not
// schedule deadlines.
func (c *Controller) NextDeadline() (time.Time, bool) {
	return time.Time{}, false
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

	s := &scope{
		config:   c.Config,
		observer: obs,
		now:      now,
		command:  env,
		streamID: c.Config.Identity().GetKey().AsStd(),
		offset:   c.offset,
	}

	var err error
	panicx.EnrichUnexpectedMessage(
		c.Config,
		"IntegrationMessageHandler",
		"HandleCommand",
		c.Config.Implementation(),
		env.Message,
		func() {
			err = c.Config.Source.Get().HandleCommand(
				ctx,
				s,
				env.Message.(dogma.Command),
			)
		},
	)

	if err == nil {
		c.offset = s.offset
	}

	return s.events, err
}

// Reset does nothing.
func (c *Controller) Reset() {
}
