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
	deviceID DeviceID

	// Every short click triggers one of these events:
	shortAction Action

	// A short click that is _not_ followed by a second click within
	// `doubleClickTimeout` triggers one of these events. But the
	// event is only fired _after_ the timeout, so it is delayed
	// relative to `shortAction`.
	singleAction Action

	// doubleAction is triggered if a short click is followed by a
	// second short click. In that case, each click also triggers a
	// `shortAction`, but no `singleAction` is triggered.
	doubleAction Action

	// longAction is triggered if the button is clicked and held. This
	// event is emitted as soon as the button emits the corresponding
	// event (but note that this may not happen very quickly).
	longAction Action

	// repeatAction is triggered repeatedly, every `repeatPeriod`, if
	// the button is held down longer than that.
	repeatAction Action

	// releaseAction is triggered if the button is released after a
	// longAction.
	releaseAction Action

	doubleClickTimeout time.Duration
	repeatPeriod       time.Duration
	maxRepeats         int

	events chan<- ButtonEvent

	// There are three possible states WRT double-clicks:
	//  1. No double-click is pending — `doubleClickTimer` is stopped
	//     and drained.
	//  2. A double-click is pending — `doubleClickTimer` is running
	//     but `doubleClickTimer.C` is empty.
	//  3. The double-click timer has just expired but we haven't
	//     noticed it yet — `doubleClickTimer` is stopped and .
	//     `doubleClickTimer.C` contains an entry.
	doubleClickTimer *time.Timer

	done chan struct{}
}

func newButton(ctx context.Context, deviceID DeviceID, name string) *Button {
	events := make(chan ButtonEvent)

	// Create a new timer that starts out disabled.
	timer := time.NewTimer(1 * time.Hour)
	if !timer.Stop() {
		<-timer.C
	}

	b := Button{
		deviceID:      deviceID,
		shortAction:   Action(fmt.Sprintf("button_%s_short", name)),
		singleAction:  Action(fmt.Sprintf("button_%s_single", name)),
		doubleAction:  Action(fmt.Sprintf("button_%s_double", name)),
		longAction:    Action(fmt.Sprintf("button_%s_long", name)),
		repeatAction:  Action(fmt.Sprintf("button_%s_repeat", name)),
		releaseAction: Action(fmt.Sprintf("button_%s_release", name)),

		doubleClickTimeout: 500 * time.Millisecond,
		repeatPeriod:       250 * time.Millisecond,
		maxRepeats:         40,

		events:           events,
		doubleClickTimer: timer,
		done:             make(chan struct{}),
	}
	go b.run(ctx, events)
	return &b
}

func (b *Button) run(ctx context.Context, events <-chan ButtonEvent) {
	defer close(b.done)

	var service *ga.Service
	var state ga.State

	for {
		// This top-level select is only executed when the button is
		// (or at least believed to be) unpressed.
		select {
		case ev := <-events:
			service, state = ev.service, ev.state
			switch ev.input {
			case ClickInput:
				b.clicked(ctx, service, state)
			case PressInput:
				b.held(ctx, service, state, events)
			case ReleaseInput:
				// That's strange; we thought that the button was
				// already unpressed. Ignore the event.
			}
		case <-b.doubleClickTimer.C:
			// The click that started the timer _wasn't_ the start of
			// a double-click sequence. Emit a special event for
			// listeners that want to distinguish between single and
			// double clicks and are willing to accept a delay in
			// processing single clicks:
			b.fireAction(service, state, b.singleAction)
		case <-ctx.Done():
			return
		}
	}
}

// clicked handles a short button click, emitting a `shortAction` in
// any case and possibly also treating it as the first or second click
// of a double-click.
func (b *Button) clicked(ctx context.Context, service *ga.Service, state ga.State) {
	// Every click triggers a `shortAction` event:
	b.fireAction(service, state, b.shortAction)

	// Now let's see if there was a single click pending,
	// waiting for a possible double click. This is the
	// case iff the timer is currently running:
	if b.doubleClickTimer.Stop() {
		// The timer was still running. This means that
		// this is the second click of a double-click
		// pair.
		b.fireAction(service, state, b.doubleAction)
	} else {
		select {
		case <-b.doubleClickTimer.C:
			// It _just now_ timed out. Count that as a
			// double-click, too:
			b.fireAction(service, state, b.doubleAction)
		default:
			// The timer wasn't even running. This is not
			// the second click of a pending double-click,
			// but it could be the first click with a
			// second click yet to come. Start the timer:
			b.doubleClickTimer.Reset(b.doubleClickTimeout)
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
				b.clicked(ctx, ev.service, ev.state)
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
