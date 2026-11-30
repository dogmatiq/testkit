package testkit

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/dogmatiq/enginekit/config"
	"github.com/dogmatiq/enginekit/message"
	"github.com/dogmatiq/testkit/envelope"
	"github.com/dogmatiq/testkit/fact"
	"github.com/dogmatiq/testkit/internal/inflect"
)

// reportNoMatch is used by message-related predicates to build a test report
// when no "best-match" message is found.
func reportNoMatch(rep *Report, t *tracker) {
	s := rep.Section(suggestionsSection)

	if t.dispatchSkipped != nil {
		reportDispatchSkipped(rep, *t.dispatchSkipped)
		return
	}

	allDisabled := true
	var relevant []string

	if t.dispatchBegun {
		for ht := range config.HandlerTypes() {
			e := t.enabled[ht]

			if ht.RouteCapabilities().DirectionOf(t.kind).Has(config.OutboundDirection) {
				relevant = append(relevant, ht.String())

				if e {
					allDisabled = false
				} else {
					s.AppendListItem(
						fmt.Sprintf("enable %s handlers using the EnableHandlerType() option", ht),
					)
				}
			}
		}

		if !t.options.MatchDispatchCycleStartedFacts {
			if allDisabled {
				rep.Explanation = "no relevant handler types were enabled"
				return
			}

			if len(t.engagedOrder) == 0 {
				rep.Explanation = fmt.Sprintf(
					"no relevant handlers (%s) were engaged",
					strings.Join(relevant, " or "),
				)
				s.AppendListItem("check the application's routing configuration")
				return
			}
		}
	}

	if t.total == 0 {
		rep.Explanation = "no messages were produced at all"
	} else if t.produced == 0 {
		rep.Explanation = inflect.Sprint(t.kind, "no <messages> were <produced> at all")
	} else if t.options.MatchDispatchCycleStartedFacts {
		rep.Explanation = inflect.Sprint(t.kind, "nothing <produced> a matching <message>")
	} else {
		rep.Explanation = inflect.Sprint(t.kind, "none of the engaged handlers <produced> a matching <message>")
	}

	for _, n := range t.engagedOrder {
		s.AppendListItem("verify the logic within the '%s' %s message handler", n, t.engagedType[n])
	}

	// Only commands can be produced outside of a handler, via a
	// dogma.CommandExecutor.
	if t.options.MatchDispatchCycleStartedFacts && t.kind == message.CommandKind {
		s.AppendListItem(inflect.Sprint(t.kind, "verify the logic within the code that uses the <dispatcher>"))
	}
}

// reportDispatchSkipped populates rep when the message that was dispatched by
// the action could not be routed to any handler, and hence nothing happened.
func reportDispatchSkipped(rep *Report, f fact.DispatchCycleSkipped) {
	mt := message.TypeOf(f.Envelope.Message)

	switch f.Reason {
	case fact.UnroutedMessageType:
		rep.Explanation = inflect.Sprintf(
			mt.Kind(),
			"no handlers within the application have routes for the %s <message>",
			mt,
		)
	case fact.OutboundOnlyMessageType:
		rep.Explanation = inflect.Sprintf(
			mt.Kind(),
			"no handlers within the application have inbound routes for the %s <message>, it is only ever <produced>",
			mt,
		)
	}

	// Name the handler types that are able to handle this kind of message so
	// that the suggestion doesn't read as though any handler will do.
	var handlerTypes []string
	for ht := range config.HandlerTypes() {
		if ht.RouteCapabilities().DirectionOf(mt.Kind()).Has(config.InboundDirection) {
			handlerTypes = append(handlerTypes, ht.String())
		}
	}

	// A command is handled by exactly one handler, whereas an event may be
	// handled by any number of them.
	quantifier := "the"
	if mt.Kind() == message.EventKind {
		quantifier = "each"
	}

	rep.Section(suggestionsSection).AppendListItem(
		inflect.Sprintf(
			mt.Kind(),
			"add a <handles-route>[%s]() route to %s %s that should handle this <message>",
			mt,
			quantifier,
			strings.Join(handlerTypes, " or "),
		),
	)
}

// reportImpossible populates rep for expectations that can never be satisfied
// because the message type cannot possibly be produced. It returns true if the
// type is impossible, in which case the caller should return early.
func reportImpossible(
	rep *Report,
	app *config.Application,
	options PredicateOptions,
	t message.Type,
) bool {
	if t.ReflectType().Kind() == reflect.Interface {
		return false
	}

	if !app.RouteSet().HasMessageType(t) {
		rep.Explanation = inflect.Sprintf(
			t.Kind(),
			"a <message> of type %s can never be <produced>, the application does not use this message type",
			t,
		)

		rep.Section(suggestionsSection).AppendListItem(
			fmt.Sprintf(
				"add a route for %s to the application's configuration",
				t,
			),
		)

		return true
	}

	if !options.MatchDispatchCycleStartedFacts {
		// If we're NOT matching messages from DispatchCycleStarted facts that
		// means this expectation can only ever pass if the message is produced
		// by a handler.
		if !app.RouteSet().DirectionOf(t).Has(config.OutboundDirection) {
			rep.Explanation = inflect.Sprintf(
				t.Kind(),
				"no handlers <produce> <messages> of type %s, it is only ever consumed",
				t,
			)
			rep.Section(suggestionsSection).AppendListItem(
				fmt.Sprintf(
					"add an outbound route for %s to a handler in the application's configuration",
					t,
				),
			)
			return true
		}
	}

	return false
}

// tracker is a fact.Observer used by expectations that need to keep track of
// information about handlers and the messages they produce.
type tracker struct {
	// kind is the kind of message the tracker is expecting to find.
	kind message.Kind

	// options is the set of options passed to the predicate.
	options PredicateOptions

	// dispatchBegun is true if at least one dispatch or tick cycle was started.
	dispatchBegun bool

	// dispatchSkipped is the fact describing why a dispatch cycle was
	// dispatchSkipped, if any.
	dispatchSkipped *fact.DispatchCycleSkipped

	// total is the total number of messages that were produced.
	total int

	// produced is the number of messages of the expected kind that were
	// produced.
	produced int

	// engagedOrder and engagedType track the set of handlers that *could* have
	// produced the expected message.
	engagedOrder []string
	engagedType  map[string]config.HandlerType

	// enabled is the set of handler types that are enabled during the test.
	enabled map[config.HandlerType]bool
}

// Notify updates the tracker's state in response to a new fact.
//
// It returns the envelope containing the message that was tracked.
func (t *tracker) Notify(f fact.Fact) (*envelope.Envelope, bool) {
	switch x := f.(type) {
	case fact.DispatchCycleBegun:
		t.dispatchBegun = true
		t.enabled = x.EnabledHandlerTypes
		if t.options.MatchDispatchCycleStartedFacts {
			t.messageProduced(x.Envelope)
			return x.Envelope, true
		}
	case fact.DispatchCycleSkipped:
		t.dispatchSkipped = &x
	case fact.HandlingBegun:
		t.updateEngaged(
			x.Handler.Identity().GetName(),
			x.Handler.HandlerType(),
		)
	case fact.EventRecordedByAggregate:
		t.messageProduced(x.EventEnvelope)
		return x.EventEnvelope, true
	case fact.EventRecordedByIntegration:
		t.messageProduced(x.EventEnvelope)
		return x.EventEnvelope, true
	case fact.CommandExecutedByProcess:
		t.messageProduced(x.CommandEnvelope)
		return x.CommandEnvelope, true
	case fact.DeadlineScheduledByProcess:
		t.messageProduced(x.DeadlineEnvelope)
		return x.DeadlineEnvelope, true
	}

	return nil, false
}

func (t *tracker) updateEngaged(n string, ht config.HandlerType) {
	if ht.RouteCapabilities().DirectionOf(t.kind).Has(config.OutboundDirection) {
		if t.engagedType == nil {
			t.engagedType = map[string]config.HandlerType{}
		}

		if _, ok := t.engagedType[n]; !ok {
			t.engagedOrder = append(t.engagedOrder, n)
			t.engagedType[n] = ht
		}
	}
}

func (t *tracker) messageProduced(env *envelope.Envelope) {
	t.total++

	if message.KindOf(env.Message) == t.kind {
		t.produced++
	}
}
