package lights

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	ga "saml.dev/gome-assistant"
	gaapp "saml.dev/gome-assistant/app"
)

type LightEvent any

type Light struct {
	app *gaapp.App

	target ga.Target

	attributes LightAttributes

	lightCurve LightCurve

	events chan<- LightEvent
	timer  *time.Timer

	done chan struct{}
}

func NewLight(
	ctx context.Context, app *gaapp.App, target ga.Target, lightCurve LightCurve,
) (*Light, error) {
	events := make(chan LightEvent)

	// Create a new timer that starts out disabled.
	timer := time.NewTimer(1 * time.Hour)
	if !timer.Stop() {
		<-timer.C
	}

	// Read the light's current state:
	state, err := app.State.Get(target.EntityID)
	if err != nil {
		return nil, fmt.Errorf("getting light state: %w", err)
	}

	// Parse out the light's attributes:
	var lightEntity LightEntity
	json.Unmarshal(state.Raw, lightEntity)

	l := Light{
		app:        app,
		target:     target,
		attributes: lightEntity.Attributes,
		lightCurve: lightCurve,
		events:     events,
		timer:      timer,
		done:       make(chan struct{}),
	}

	go l.run(ctx, events, state.State == "on")

	return &l, nil
}

func (l *Light) run(ctx context.Context, events <-chan LightEvent, on bool) {
	defer close(l.done)

	// FIXME: initialize the state correctly.
	var state lightState = lightStateOff{}
	if on {
		state = lightStateOn{}
	}

	for {
		var err error
		state, err = state.Run(ctx, l, events)
		if err != nil {
			// FIXME: log error
			return
		}
	}
}

type lightState interface {
	Name() string

	// Run implements the state and returns the next state.
	Run(ctx context.Context, l *Light, events <-chan LightEvent) (lightState, error)
}

type lightStateOff struct {
}

func (lightStateOff) Name() string { return "Off" }

func (ls lightStateOff) Run(
	ctx context.Context, l *Light, events <-chan LightEvent,
) (lightState, error) {
	for {
		select {
		case ev := <-events:
			switch ev := ev.(type) {
			case lightOnEvent:
				response, err := l.app.Service.Light.TurnOn(
					l.target, l.lightCurve.GetServiceData(),
				)
				if err != nil {
					// FIXME:
					return nil, err
				}
				// FIXME:
				_ = response
				return lightStateOn{}, nil
			case lightOnTemporarilyEvent:
				response, err := l.app.Service.Light.TurnOn(
					l.target, l.lightCurve.GetServiceData(),
				)
				if err != nil {
					// FIXME:
					return nil, err
				}
				// FIXME:
				_ = response
				expiration := time.Now().Add(ev.duration)
				return lightStateTemporarilyOn{expiration: expiration}, nil
			case lightBrightnessStepEvent:
				// FIXME: maybe turn light on if it is a brightness increase?
			case lightColorStepEvent:
			case lightOffEvent:
			default:
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type lightStateOn struct {
}

func (ls lightStateOn) Name() string { return "On" }

func (ls lightStateOn) Run(
	ctx context.Context, l *Light, events <-chan LightEvent,
) (lightState, error) {
	l.timer.Reset(1 * time.Minute)
	defer func() {
		if !l.timer.Stop() {
			<-l.timer.C
		}
	}()
	for {
		select {
		case ev := <-events:
			switch ev.(type) {
			case lightOnEvent:
				// The light is already on.
			case lightOnTemporarilyEvent:
				// The light is already on.
			case lightOffEvent:
				response, err := l.app.Service.Light.TurnOff(l.target)
				if err != nil {
					// FIXME:
					return nil, err
				}
				// FIXME:
				_ = response
				return lightStateOff{}, nil
			case lightBrightnessStepEvent:
				// FIXME
			case lightColorStepEvent:
				// FIXME
			default:
			}
		case <-l.timer.C:
			// Adjust the brightness every minute:
			l.timer.Reset(1 * time.Minute)
			err := l.UpdateBrightness()
			if err != nil {
				// FIXME:
				return nil, err
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type lightStateTemporarilyOn struct {
	expiration time.Time
}

func (ls lightStateTemporarilyOn) Name() string {
	return fmt.Sprintf("On for %s", time.Until(ls.expiration))
}

func (ls lightStateTemporarilyOn) Run(
	ctx context.Context, l *Light, events <-chan LightEvent,
) (lightState, error) {
	// FIXME: should adjust the color temperature in this state, too.
	l.timer.Reset(time.Until(ls.expiration))
	for {
		select {
		case ev := <-events:
			switch ev := ev.(type) {
			case lightOnEvent:
				if !l.timer.Stop() {
					<-l.timer.C
				}
				return lightStateOn{}, nil
			case lightOnTemporarilyEvent:
				expiration := time.Now().Add(ev.duration)
				if expiration.After(ls.expiration) {
					// Extend the expiration to the new value:
					if !l.timer.Stop() {
						<-l.timer.C
					}
					ls.expiration = expiration
					l.timer.Reset(time.Until(ls.expiration))
				}
			case lightOffEvent:
				if !l.timer.Stop() {
					<-l.timer.C
				}
				response, err := l.app.Service.Light.TurnOff(l.target)
				if err != nil {
					// FIXME:
					return nil, err
				}
				// FIXME:
				_ = response
				return lightStateOff{}, nil
			case lightBrightnessStepEvent:
				// FIXME
			case lightColorStepEvent:
				// FIXME
			default:
			}
		case <-l.timer.C:
			response, err := l.app.Service.Light.TurnOff(l.target)
			if err != nil {
				// FIXME:
				return nil, err
			}
			// FIXME:
			_ = response
			return lightStateOff{}, nil
		case <-ctx.Done():
			if !l.timer.Stop() {
				<-l.timer.C
			}
			return nil, ctx.Err()
		}
	}
}

type lightOnEvent struct {
}

func (l *Light) TurnOn() {
	select {
	case l.events <- lightOnEvent{}:
	case <-l.done:
	}
}

type lightOnTemporarilyEvent struct {
	duration time.Duration
}

func (l *Light) TurnOnTemporarily(duration time.Duration) {
	select {
	case l.events <- lightOnTemporarilyEvent{duration: duration}:
	case <-l.done:
	}
}

type lightOffEvent struct {
}

func (l *Light) TurnOff() {
	select {
	case l.events <- lightOffEvent{}:
	case <-l.done:
	}
}

type lightBrightnessStepEvent struct {
	step float64
}

func (l *Light) BrightnessStep(step float64) {
	select {
	case l.events <- lightBrightnessStepEvent{step: step}:
	case <-l.done:
	}
}

func (l *Light) BrightnessUp(step float64) {
	l.BrightnessStep(step)
}

func (l *Light) BrightnessDown(step float64) {
	l.BrightnessStep(-step)
}

type lightColorStepEvent struct {
	step float64
}

func (l *Light) ColorUp(step float64) {
	select {
	case l.events <- lightColorStepEvent{step: step}:
	case <-l.done:
	}
}

func (l *Light) ColorDown(step float64) {
	select {
	case l.events <- lightColorStepEvent{step: -step}:
	case <-l.done:
	}
}

func (l Light) UpdateBrightness() error {
	response, err := l.app.Service.Light.TurnOn(
		l.target, l.lightCurve.GetServiceData(),
	)
	if err != nil {
		// FIXME:
		return err
	}
	// FIXME:
	_ = response
	return nil
}
