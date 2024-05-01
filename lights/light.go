package lights

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nathan-osman/go-sunrise"
	ga "saml.dev/gome-assistant"
	gaapp "saml.dev/gome-assistant/app"
)

type LightEvent any

type Light struct {
	app *gaapp.App

	target ga.Target
	name   string

	events chan<- LightEvent
	timer  *time.Timer

	done chan struct{}
}

func NewLight(ctx context.Context, app *gaapp.App, target ga.Target, name string) *Light {
	events := make(chan LightEvent)

	// Create a new timer that starts out disabled.
	timer := time.NewTimer(1 * time.Hour)
	if !timer.Stop() {
		<-timer.C
	}

	l := Light{
		app:    app,
		target: target,
		name:   name,
		events: events,
		timer:  timer,
		done:   make(chan struct{}),
	}

	go l.run(ctx, events)

	return &l
}

func (l *Light) run(ctx context.Context, events <-chan LightEvent) {
	defer close(l.done)

	// FIXME: initialize the state correctly.
	var state lightState = lightStateOff{}

	for {
		var err error
		state, err = state.Run(ctx, l, events)
		if err != nil {
			// FIXME: log error
			return
		}
	}
}

type ServiceData struct {
	Brightness int `json:"brightness,omitempty"`
	ColorTemp  int `json:"color_temp,omitempty"`
}

func (l *Light) turnOnServiceData() any {
	elevation := sunrise.Elevation(
		l.app.State.Latitude(), l.app.State.Longitude(), time.Now(),
	)

	var fraction float64
	switch {
	case elevation < -10.0:
		fraction = 0
	case elevation > 10.0:
		fraction = 1.0
	default:
		fraction = (elevation - -10.0) / (10.0 - -10.0)
	}

	serviceData := ServiceData{
		Brightness: int(255 * (0.2 + fraction*(1.0-0.2))),
		ColorTemp:  int(2202 + fraction*(4000-2202)),
	}

	slog.Info("current elevation", "elevation", elevation, "service_data", serviceData)

	return serviceData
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
				response, err := l.app.Service.Light.TurnOn(l.target, l.turnOnServiceData())
				if err != nil {
					// FIXME:
					return nil, err
				}
				// FIXME:
				_ = response
				return lightStateOn{}, nil
			case lightOnTemporarilyEvent:
				response, err := l.app.Service.Light.TurnOn(l.target, l.turnOnServiceData())
				if err != nil {
					// FIXME:
					return nil, err
				}
				// FIXME:
				_ = response
				expiration := time.Now().Add(ev.duration)
				return lightStateTemporarilyOn{expiration: expiration}, nil
			case lightBrightnessStepEvent:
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
			case lightColorStepEvent:
			default:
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
			case lightColorStepEvent:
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

func (l *Light) BrightnessUp(step float64) {
	select {
	case l.events <- lightBrightnessStepEvent{step: step}:
	case <-l.done:
	}
}

func (l *Light) BrightnessDown(step float64) {
	select {
	case l.events <- lightBrightnessStepEvent{step: -step}:
	case <-l.done:
	}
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
