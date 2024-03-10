package zha

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	ga "saml.dev/gome-assistant"
)

type Input int

const (
	ClickInput Input = iota
	PressInput
	ReleaseInput
)

type ButtonEvent struct {
	input   Input
	service *ga.Service
	state   ga.State
}

type Action string

type Button struct {
	deviceID      DeviceID
	shortAction   Action
	longAction    Action
	repeatAction  Action
	releaseAction Action
	doubleAction  Action

	repeatPeriod       time.Duration
	maxRepeats         int

	events chan<- ButtonEvent
	done   chan struct{}
}

func newButton(ctx context.Context, deviceID DeviceID, name string) *Button {
	events := make(chan ButtonEvent)
	b := Button{
		deviceID:      deviceID,
		shortAction:   Action(fmt.Sprintf("button_%s_short", name)),
		longAction:    Action(fmt.Sprintf("button_%s_long", name)),
		repeatAction:  Action(fmt.Sprintf("button_%s_repeat", name)),
		releaseAction: Action(fmt.Sprintf("button_%s_release", name)),
		doubleAction:  Action(fmt.Sprintf("button_%s_double", name)),

		repeatPeriod:       250 * time.Millisecond,
		maxRepeats:         40,

		events: events,
		done:   make(chan struct{}),
	}
	go b.run(ctx, events)
	return &b
}

func (b *Button) run(ctx context.Context, events <-chan ButtonEvent) {
	defer close(b.done)
	for {
		// This top-level select is only executed when the button is
		// (or at least believed to be) unpressed.
		select {
		case ev := <-events:
			switch ev.input {
			case ClickInput:
				b.fireAction(ev.service, ev.state, b.shortAction)
			case PressInput:
				b.held(ctx, ev.service, ev.state, events)
			case ReleaseInput:
				// That's strange; we thought that the button was
				// already unpressed. Ignore the event.
			}
		case <-ctx.Done():
			return
		}
	}
}

// held handles event processing after the button starts being held.
// It returns when the button is released (or `ctx` expires).
func (b *Button) held(
	ctx context.Context, service *ga.Service, state ga.State, events <-chan ButtonEvent,
) {
	b.fireAction(service, state, b.longAction)
	ticker := time.NewTicker(b.repeatPeriod)
	defer ticker.Stop()
	repeats := 0
	for {
		// This select is only executed when the button is
		// (or at least believed to be) held down.
		select {
		case ev := <-events:
			switch ev.input {
			case ClickInput:
				// Let listeners know that the button is
				// no longer held down:
				b.fireAction(ev.service, ev.state, b.releaseAction)
				// …and register the click:
				b.fireAction(ev.service, ev.state, b.shortAction)
				return
			case PressInput:
				// I guess the button was released then
				// pressed again? Let listeners know that
				// the previous press is done:
				b.fireAction(ev.service, ev.state, b.releaseAction)

				// And now start a new press:
				b.fireAction(ev.service, ev.state, b.longAction)
				// The button seems to be pressed again,
				// so stay in the inner loop.
			case ReleaseInput:
				// The button is released. Tell the listeners:
				b.fireAction(ev.service, ev.state, b.releaseAction)
				// And return to the top-level loop:
				return
			}
		case <-ticker.C:
			if b.maxRepeats > 0 && repeats >= b.maxRepeats {
				// This button has been held down implausibly long.
				// Perhaps a release input got lost? In any case,
				// pretend that the button has been released:
				b.fireAction(service, state, b.releaseAction)
				return
			}
			b.fireAction(service, state, b.repeatAction)
			repeats++
		case <-ctx.Done():
			// Try not to leave any listeners hanging:
			b.fireAction(service, state, b.releaseAction)
			return
		}
	}
}

func (b *Button) fireAction(service *ga.Service, state ga.State, action Action) {
	slog.Info("firing event", "device", b.deviceID, "action", action)
	service.Event.Fire(
		"ahb_controller_event",
		map[string]any{
			"action":     action,
			"controller": b.deviceID,
		},
	)
}

func (b *Button) Short(service *ga.Service, state ga.State) {
	select {
	case b.events <- ButtonEvent{
		input:   ClickInput,
		service: service,
		state:   state,
	}:
	case <-b.done:
	}
}

func (b *Button) Long(service *ga.Service, state ga.State) {
	select {
	case b.events <- ButtonEvent{
		input:   PressInput,
		service: service,
		state:   state,
	}:
	case <-b.done:
	}
}

func (b *Button) Release(service *ga.Service, state ga.State) {
	select {
	case b.events <- ButtonEvent{
		input:   ReleaseInput,
		service: service,
		state:   state,
	}:
	case <-b.done:
	}
}
