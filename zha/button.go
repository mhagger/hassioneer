package zha

import (
	"context"
	"fmt"
	"log/slog"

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
	releaseAction Action
	doubleAction  Action

	events chan<- ButtonEvent
	done   chan struct{}
}

func newButton(ctx context.Context, deviceID DeviceID, name string) *Button {
	events := make(chan ButtonEvent)
	b := Button{
		deviceID:      deviceID,
		shortAction:   Action(fmt.Sprintf("button_%s_short", name)),
		longAction:    Action(fmt.Sprintf("button_%s_long", name)),
		releaseAction: Action(fmt.Sprintf("button_%s_release", name)),
		doubleAction:  Action(fmt.Sprintf("button_%s_double", name)),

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
				b.fireAction(ev.service, ev.state, b.longAction)
			case ReleaseInput:
				b.fireAction(ev.service, ev.state, b.releaseAction)
			}
		case <-ctx.Done():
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
