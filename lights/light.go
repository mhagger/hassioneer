package lights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	ga "saml.dev/gome-assistant"
	gaapp "saml.dev/gome-assistant/app"
	"saml.dev/gome-assistant/websocket"
)

const (
	ReactToChangeEvents = true

	MinBrightness int = 3

	// AutoOffByFading indicates whether a light that is temporarily
	// on should fade off slowly when it is automatically turned off.
	TurnOffByFading = true

	// ShortestTickDuration is the shortest time between events that
	// we will generate for any single thing, to avoid flooding the
	// network with commands.
	ShortestTickDuration = 100 * time.Millisecond

	// FadeOffSlewDuration is the time that it would take to fade the
	// light from full brightness to off when turning off
	// automatically after "temporarily on" mode. (If the light starts
	// off at less than full brightness, fading it off will happen
	// in less time.)
	FadeOffSlewDuration = 15 * time.Second
)

type LightEvent fmt.Stringer

// DeadTime is the length of time, after we make a change to the
// light, during which we ignore `state_changed` events.
var DeadTime = 750 * time.Millisecond

type Light struct {
	app *gaapp.App

	target ga.Target

	entity Entity

	autoOff time.Duration

	// If the light is dimmed below its minimum brightness value,
	// should it turn off (as opposed to staying at its minimum
	// value)?
	dimToOff bool

	lightCurve LightCurve

	subscription websocket.Subscription

	// If the user adjusts the light brightness or color temperature
	// via some other mechanism, we want to respect their change. We
	// listen to `state_changed` events to detect when that happens.
	// But if we cause a change to the light ourselves (e.g., via an
	// `ahb_target_event` or an adjustment based on the light curve),
	// then our change will _also_ be reported back to us via a
	// `state_changed` event. These are _not_ user changes, so they
	// shouldn't affect our behavior.
	//
	// To implement this, every time we initiate a change, we set
	// `lastChange` to the time of the change. We then ignore
	// `state_changed` events until `DeadTime` after `lastChange`.
	lastChange time.Time

	events chan<- LightEvent

	initializedOnce sync.Once
	initialized     chan struct{}

	done chan struct{}
}

func NewLight(
	ctx context.Context, app *gaapp.App, target ga.Target,
	autoOff time.Duration, dimToOff bool, lightCurve LightCurve,
) (*Light, error) {
	events := make(chan LightEvent, 5)

	// Read the light's current state:
	state, err := app.State.Get(target.EntityID)
	if err != nil {
		return nil, fmt.Errorf("getting light state: %w", err)
	}

	// Parse out the light's attributes:
	var lightEntity Entity
	json.Unmarshal(state.Raw, lightEntity)

	l := Light{
		app:         app,
		target:      target,
		entity:      lightEntity,
		autoOff:     autoOff,
		dimToOff:    dimToOff,
		lightCurve:  lightCurve,
		events:      events,
		initialized: make(chan struct{}),
		done:        make(chan struct{}),
	}

	if err := l.subscribeEntity(); err != nil {
		return nil, fmt.Errorf("subscribing to light changes: %w", err)
	}

	go func() {
		l.run(ctx, events, state.State == "on")
		slog.Info(
			"light handler exited",
			"light", l.target,
		)
	}()

	return &l, nil
}

func (l *Light) defaultOnState(adjusting bool) lightState {
	if l.autoOff != 0 {
		return lightStateTemporarilyOn{
			expiration: time.Now().Add(l.autoOff),
			adjusting:  adjusting,
		}
	} else {
		return lightStateOn{
			adjusting: adjusting,
		}
	}
}

func (l *Light) turnOn(sd ServiceData) (any, error) {
	l.lastChange = time.Now()
	return l.app.Service.Light.TurnOn(l.target, sd)
}

func (l *Light) turnOff() (any, error) {
	l.lastChange = time.Now()
	return l.app.Service.Light.TurnOff(l.target)
}

// userAdjustment returns true iff the change from `oldState` to
// `newState` appears to be a user adjustment of the light.
func (l *Light) userAdjustment(oldState, newState Entity) bool {
	elapsed := time.Since(l.lastChange)
	if elapsed < DeadTime {
		// We've recently made a change to the light. The change event
		// is probably that change being reported back to us, so
		// ignore it.
		//
		// FIXME: we could be more discerning about whether this
		// change event actually reflects one of our changes. Maybe we
		// could check the actor? Maybe we need to consider what our
		// last change was? Maybe we could check that the brightness
		// (for example) is not the same as the last brightness that
		// we set?
		slog.Debug(
			"self state_changed event (ignored)",
			"light", l.target,
			"elapsed_since_last_change", elapsed,
			"old_state", oldState,
			"new_state", newState,
		)
		return false
	}

	if newState.Attributes.Brightness != oldState.Attributes.Brightness {
		slog.Debug(
			"user state_changed event (brightness)",
			"light", l.target,
			"elapsed_since_last_change", elapsed,
			"old_state", oldState,
			"new_state", newState,
		)
		return true
	}

	if newState.Attributes.ColorTempKelvin != oldState.Attributes.ColorTempKelvin {
		slog.Debug(
			"user state_changed event (color)",
			"light", l.target,
			"elapsed_since_last_change", elapsed,
			"old_state", oldState,
			"new_state", newState,
		)
		return true
	}

	slog.Debug(
		"uninteresting state_changed event (ignored)",
		"light", l.target,
		"elapsed_since_last_change", elapsed,
		"old_state", oldState,
		"new_state", newState,
	)
	return false
}

func (l *Light) run(ctx context.Context, events <-chan LightEvent, on bool) {
	defer close(l.done)

	var state lightState = lightStateOff{}
	if on {
		state = l.defaultOnState(true)
	}

	slog.Info("inferred light initial status",
		"light", l.target,
		"state", state,
	)

	for {
		var err error
		state, err = state.Run(ctx, l, events)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			slog.Error(
				"Light.run() error; terminating",
				"light", l.target,
				"error", err,
			)
			return
		}
	}
}

type lightState interface {
	fmt.Stringer

	// Run implements the state and returns the next state.
	Run(ctx context.Context, l *Light, events <-chan LightEvent) (lightState, error)
}

type lightStateOff struct {
}

func (lightStateOff) String() string { return "Off" }

func (ls lightStateOff) Run(
	ctx context.Context, l *Light, events <-chan LightEvent,
) (lightState, error) {
	for {
		select {
		case ev := <-events:
			slog.Debug(
				"processing event",
				"light", l.target,
				"state", ls,
				"event", ev,
			)

			switch ev := ev.(type) {
			case lightOnEvent:
				sd := l.lightCurve.GetServiceData(true)
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error(
						"failed to turn on light following event",
						"error", err,
					)
					continue
				}
				return l.defaultOnState(true), nil
			case lightOnTemporarilyEvent:
				sd := l.lightCurve.GetServiceData(false)
				if !sd.On() {
					continue
				}
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error(
						"failed to turn on light temporarily",
						"error", err,
					)
					continue
				}
				return lightStateTemporarilyOn{
					expiration: time.Now().Add(ev.duration),
					adjusting:  true,
				}, nil
			case lightOffEvent:
				// The light should already be off. This should be a
				// NOOP, but turn it off again anyway in case it's out
				// of sync:
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on event",
						"error", err,
					)
				}
			case lightFadeOffEvent:
				// The light should already be off. This should be a
				// NOOP, but turn it off again anyway in case it's out
				// of sync:
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on event",
						"error", err,
					)
				}
			case lightBrightnessStepEvent:
				if ev.step <= 0 {
					continue
				}
				// It's a brightness increase. Turn the light on. Get
				// the starting settings from the light curve…
				sd := l.lightCurve.GetServiceData(true)
				// …and use the color from there, but start at the
				// minimum brightness:
				sd.Brightness = MinBrightness
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error("failed to turn on light", "error", err)
					continue
				}
				return l.defaultOnState(false), nil
			case lightColorStepEvent:
				// Do nothing.
			case lightStateChangedEvent:
				oldEntity := l.entity
				var err error
				l.entity, err = websocket.ApplyChange(ev.msg, l.target.EntityID, l.entity)
				if err != nil {
					slog.Error(
						"updating light entity based on state changed message",
						"event", ev.msg,
						"error", err,
					)
					break
				}

				slog.Debug("received state changed event",
					"state", ls,
					"light", l.target,
					"old-entity", oldEntity,
					"new-entity", l.entity,
					"reacting", ReactToChangeEvents,
				)

				if !ReactToChangeEvents {
					break
				}

				switch {
				case !oldEntity.State.On() && l.entity.State.On():
					// Light turned on via some other mechanism.
					// Switch to the correct brightness, then
					// transition to "on" mode.
					sd := l.lightCurve.GetServiceData(true)
					_, err := l.turnOn(sd)
					if err != nil {
						slog.Error(
							"failed to reinitialize light",
							"error", err,
						)
					}
					return l.defaultOnState(true), nil
				}
			case lightReportStatusEvent:
				slog.Info("light status",
					"light", l.target,
					"state", ls,
				)
			default:
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type lightStateOn struct {
	adjusting bool
}

func (ls lightStateOn) String() string {
	if ls.adjusting {
		return "On (adjusting)"
	}
	return "On"
}

func (ls lightStateOn) Run(
	ctx context.Context, l *Light, events <-chan LightEvent,
) (lightState, error) {
	var tick <-chan time.Time
	if ls.adjusting {
		// Adjust the brightness every minute:
		tick = time.Tick(1 * time.Minute)
	}
	for {
		select {
		case ev := <-events:
			slog.Debug(
				"processing event",
				"light", l.target,
				"state", ls,
				"event", ev,
			)

			switch ev := ev.(type) {
			case lightOnEvent:
				// The light should have been on already. But turn it
				// on again, in case it was out of sync.
				sd := l.lightCurve.GetServiceData(true)
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error(
						"failed to turn on light following event",
						"error", err,
					)
				}
			case lightOnTemporarilyEvent:
				// The light should have been on already. But turn it
				// on again, in case it was out of sync.
				sd := l.lightCurve.GetServiceData(true)
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error(
						"failed to turn on light following event",
						"error", err,
					)
				}
			case lightOffEvent:
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on event",
						"error", err,
					)
				}
				return lightStateOff{}, nil
			case lightFadeOffEvent:
				return l.enterFadingOffState(ev.slewDuration)
			case lightBrightnessStepEvent:
				if l.entity.Attributes.Brightness == nil {
					// Unexpected. Do nothing.
					continue
				}
				oldBrightness := *l.entity.Attributes.Brightness
				newBrightness := oldBrightness + int(ev.step)
				if newBrightness < MinBrightness {
					if l.dimToOff {
						// Turn off light.
						_, err := l.turnOff()
						if err != nil {
							slog.Error(
								"turning light off based on brightness changed",
								"error", err,
							)
							continue
						}
						return lightStateOff{}, nil
					} else {
						newBrightness = MinBrightness
					}
				} else if newBrightness > 255 {
					newBrightness = 255
				}
				_, err := l.turnOn(ServiceData{Brightness: newBrightness})
				if err != nil {
					slog.Error(
						"adjusting light brightness based on brightness up/down",
						"error", err,
					)
				}
				return l.defaultOnState(false), nil
			case lightColorStepEvent:
				if l.entity.Attributes.ColorTempKelvin == nil {
					// Unexpected. Do nothing.
					continue
				}
				oldColor := *l.entity.Attributes.ColorTempKelvin
				newColor := oldColor + int(ev.step)
				if newColor < l.entity.Attributes.MinColorTempKelvin {
					newColor = l.entity.Attributes.MinColorTempKelvin
				} else if newColor > l.entity.Attributes.MaxColorTempKelvin {
					newColor = l.entity.Attributes.MaxColorTempKelvin
				}
				_, err := l.turnOn(ServiceData{ColorTempKelvin: int(float64(newColor))})
				if err != nil {
					slog.Error(
						"adjusting light color based on color up/down",
						"error", err,
					)
					continue
				}
				return l.defaultOnState(false), nil
			case lightStateChangedEvent:
				oldEntity := l.entity
				var err error
				l.entity, err = websocket.ApplyChange(ev.msg, l.target.EntityID, l.entity)
				if err != nil {
					slog.Error(
						"updating light entity based on state changed message",
						"event", ev.msg,
						"error", err,
					)
					break
				}

				slog.Debug("received state changed event",
					"state", ls,
					"light", l.target,
					"old-entity", oldEntity,
					"new-entity", l.entity,
					"reacting", ReactToChangeEvents,
				)

				if !ReactToChangeEvents {
					break
				}

				switch {
				case oldEntity.State.On() && !l.entity.State.On():
					// Light turned off via some other mechanism.
					// Transition to "off" mode.
					return lightStateOff{}, nil
				case l.userAdjustment(oldEntity, l.entity):
					// The user has adjusted the light "manually".
					// Keep the brightness and/or color temperature
					// that they set (i.e., stop adjusting those
					// ourselves):
					return l.defaultOnState(false), nil
				}
			case lightReportStatusEvent:
				slog.Info("light status",
					"light", l.target,
					"state", ls,
				)
			default:
			}
		case <-tick:
			sd := l.lightCurve.GetServiceData(true)
			err := l.UpdateBrightness(sd)
			if err != nil {
				slog.Error(
					"updating light brightness",
					"error", err,
				)
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type lightStateTemporarilyOn struct {
	expiration time.Time
	adjusting  bool
}

func (ls lightStateTemporarilyOn) String() string {
	if ls.adjusting {
		return fmt.Sprintf("On for %s (adjusting)", time.Until(ls.expiration))
	}
	return fmt.Sprintf("On for %s", time.Until(ls.expiration))
}

func (ls lightStateTemporarilyOn) Run(
	ctx context.Context, l *Light, events <-chan LightEvent,
) (lightState, error) {
	timer := time.NewTimer(time.Until(ls.expiration))
	defer timer.Stop()

	var tick <-chan time.Time
	if ls.adjusting {
		// Adjust the brightness every minute:
		tick = time.Tick(1 * time.Minute)
	}

	for {
		select {
		case ev := <-events:
			slog.Debug(
				"processing event",
				"light", l.target,
				"state", ls,
				"event", ev,
			)

			switch ev := ev.(type) {
			case lightOnEvent:
				// The light should have been on already. But turn it
				// on again, in case it was out of sync.
				sd := l.lightCurve.GetServiceData(true)
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error(
						"failed to turn on light following event",
						"error", err,
					)
				}
				return l.defaultOnState(true), nil
			case lightOnTemporarilyEvent:
				expiration := time.Now().Add(ev.duration)
				if expiration.After(ls.expiration) {
					// Extend the expiration to the new value:
					if !timer.Stop() {
						<-timer.C
					}
					ls.expiration = expiration
					timer.Reset(time.Until(ls.expiration))
				}
			case lightOffEvent:
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on event",
						"error", err,
					)
					continue
				}
				return lightStateOff{}, nil
			case lightFadeOffEvent:
				return l.enterFadingOffState(ev.slewDuration)
			case lightBrightnessStepEvent:
				if l.entity.Attributes.Brightness == nil {
					// Unexpected. Do nothing.
					continue
				}
				oldBrightness := *l.entity.Attributes.Brightness
				newBrightness := oldBrightness + int(ev.step)
				if newBrightness < MinBrightness {
					if l.dimToOff {
						// Turn off light.
						_, err := l.turnOff()
						if err != nil {
							slog.Error(
								"turning light off based on brightness down",
								"error", err,
							)
							continue
						}
						return lightStateOff{}, nil
					} else {
						newBrightness = MinBrightness
					}
				} else if newBrightness > 255 {
					newBrightness = 255
				}
				_, err := l.turnOn(ServiceData{Brightness: newBrightness})
				if err != nil {
					slog.Error(
						"adjusting light brightness based on brightness up/down",
						"error", err,
					)
					continue
				}
				return l.defaultOnState(false), nil
			case lightColorStepEvent:
				if l.entity.Attributes.ColorTempKelvin == nil {
					// Unexpected. Do nothing.
					continue
				}
				oldColor := *l.entity.Attributes.ColorTempKelvin
				newColor := oldColor + int(ev.step)
				if newColor < l.entity.Attributes.MinColorTempKelvin {
					newColor = l.entity.Attributes.MinColorTempKelvin
				} else if newColor > l.entity.Attributes.MaxColorTempKelvin {
					newColor = l.entity.Attributes.MaxColorTempKelvin
				}
				_, err := l.turnOn(ServiceData{ColorTempKelvin: int(float64(newColor))})
				if err != nil {
					slog.Error(
						"adjusting light color based on color up/down",
						"error", err,
					)
				}
				return l.defaultOnState(false), nil
			case lightStateChangedEvent:
				oldEntity := l.entity
				var err error
				l.entity, err = websocket.ApplyChange(ev.msg, l.target.EntityID, l.entity)
				if err != nil {
					slog.Error(
						"updating light entity based on state changed message",
						"event", ev.msg,
						"error", err,
					)
					break
				}

				slog.Debug("received state changed event",
					"state", ls,
					"light", l.target,
					"old-entity", oldEntity,
					"new-entity", l.entity,
					"reacting", ReactToChangeEvents,
				)

				if !ReactToChangeEvents {
					break
				}

				switch {
				case oldEntity.State.On() && !l.entity.State.On():
					// Light turned off via some other mechanism.
					// Transition to "off" mode.
					return lightStateOff{}, nil
				case l.userAdjustment(oldEntity, l.entity):
					// The user has adjusted the light "manually".
					// Keep the brightness and/or color temperature
					// that they set (i.e., stop adjusting those
					// ourselves):
					return l.defaultOnState(false), nil
				}
			case lightReportStatusEvent:
				slog.Info("light status",
					"light", l.target,
					"state", ls,
				)
			default:
			}
		case <-timer.C:
			if TurnOffByFading {
				return l.enterFadingOffState(FadeOffSlewDuration)
			} else {
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on event",
						"error", err,
					)
				}
				return lightStateOff{}, nil
			}
		case <-tick:
			sd := l.lightCurve.GetServiceData(false)
			if !sd.On() {
				// The light curve says that the light shouldn't be on
				// at this time of day. Turn it off.
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on event",
						"error", err,
					)
					continue
				}
				return lightStateOff{}, nil
			}
			err := l.UpdateBrightness(sd)
			if err != nil {
				slog.Error(
					"updating light brightness",
					"error", err,
				)
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type lightStateFadingOff struct {
	startTime time.Time
	fadeCurve Curve
	tick      <-chan time.Time
}

func (l *Light) enterFadingOffState(slewDuration time.Duration) (lightState, error) {
	slewDuration = max(slewDuration, ShortestTickDuration)

	// How often do we want to update the brightness? Ideally, the
	// time ∆t between ticks would be short enough that the maximum
	// change in that time is about 1 brightness unit. The maximum
	// rate of change of the brightness is at time 0, so let's
	// evaluate it there.
	//
	//     f(t) = 255 * exp(-t*ln(255)/T)
	//
	// , where f(t) is the brightness a time t after `startTime`, T is
	// `slewDuration`, and 255 is the maximum brightness value. Then
	//
	//     |f'(0)| = 255 * ln(255) / T
	//
	// If we solve for
	//
	//     ∆t * |f'(0)| = 1
	//
	// then we get
	//
	//     ∆t = T / (255 * ln(255))
	//
	// But never update faster than `ShortestTickDuration`.

	if l.entity.Attributes.Brightness == nil {
		// Unexpected. Transition to state "off":
		return lightStateOff{}, nil
	}
	startingBrightness := *l.entity.Attributes.Brightness

	if !(startingBrightness > MinBrightness) {
		// Go straight to state "off":
		_, err := l.turnOff()
		if err != nil {
			slog.Error(
				"turning light off because no time to fade",
				"error", err,
			)
		}
		return lightStateOff{}, nil
	}

	tickDuration := max(
		time.Duration(float64(slewDuration)/(255*math.Log(255))),
		ShortestTickDuration,
	)

	return &lightStateFadingOff{
		startTime: time.Now(),
		fadeCurve: NewExponential(
			Point{0, float64(startingBrightness)},
			Point{slewDuration.Seconds(), float64(MinBrightness)},
		),
		tick: time.Tick(tickDuration),
	}, nil
}

func (lightStateFadingOff) String() string { return "On (fading off)" }

func (ls lightStateFadingOff) Run(
	ctx context.Context, l *Light, events <-chan LightEvent,
) (lightState, error) {
	for {
		select {
		case ev := <-events:
			slog.Debug(
				"processing event",
				"light", l.target,
				"state", ls,
				"event", ev,
			)

			switch ev := ev.(type) {
			case lightOnEvent:
				sd := l.lightCurve.GetServiceData(true)
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error(
						"failed to turn on light following event",
						"error", err,
					)
					continue
				}
				return l.defaultOnState(true), nil
			case lightOnTemporarilyEvent:
				sd := l.lightCurve.GetServiceData(false)
				if !sd.On() {
					continue
				}
				_, err := l.turnOn(sd)
				if err != nil {
					slog.Error(
						"failed to turn on light temporarily",
						"error", err,
					)
					continue
				}
				return lightStateTemporarilyOn{
					expiration: time.Now().Add(ev.duration),
					adjusting:  true,
				}, nil
			case lightOffEvent:
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on event",
						"error", err,
					)
				}
				return lightStateOff{}, nil
			case lightFadeOffEvent:
				// That's what we're already doing, but maybe the user
				// is requesting a different slew duration:
				return l.enterFadingOffState(ev.slewDuration)
			case lightBrightnessStepEvent:
				if l.entity.Attributes.Brightness == nil {
					// Unexpected. Do nothing.
					continue
				}
				oldBrightness := *l.entity.Attributes.Brightness
				newBrightness := oldBrightness + int(ev.step)
				if newBrightness < MinBrightness {
					if l.dimToOff {
						// Turn off light.
						_, err := l.turnOff()
						if err != nil {
							slog.Error(
								"turning light off based on brightness changed",
								"error", err,
							)
							continue
						}
						return lightStateOff{}, nil
					} else {
						newBrightness = MinBrightness
					}
				} else if newBrightness > 255 {
					newBrightness = 255
				}
				_, err := l.turnOn(ServiceData{Brightness: newBrightness})
				if err != nil {
					slog.Error(
						"adjusting light brightness based on brightness up/down",
						"error", err,
					)
				}
				return l.defaultOnState(false), nil
			case lightColorStepEvent:
				if l.entity.Attributes.ColorTempKelvin == nil {
					// Unexpected. Do nothing.
					continue
				}
				oldColor := *l.entity.Attributes.ColorTempKelvin
				newColor := oldColor + int(ev.step)
				if newColor < l.entity.Attributes.MinColorTempKelvin {
					newColor = l.entity.Attributes.MinColorTempKelvin
				} else if newColor > l.entity.Attributes.MaxColorTempKelvin {
					newColor = l.entity.Attributes.MaxColorTempKelvin
				}
				_, err := l.turnOn(ServiceData{ColorTempKelvin: int(float64(newColor))})
				if err != nil {
					slog.Error(
						"adjusting light color based on color up/down",
						"error", err,
					)
					continue
				}
				return l.defaultOnState(false), nil
			case lightStateChangedEvent:
				oldEntity := l.entity
				var err error
				l.entity, err = websocket.ApplyChange(ev.msg, l.target.EntityID, l.entity)
				if err != nil {
					slog.Error(
						"updating light entity based on state changed message",
						"event", ev.msg,
						"error", err,
					)
					break
				}

				slog.Debug("received state changed event",
					"state", ls,
					"light", l.target,
					"old-entity", oldEntity,
					"new-entity", l.entity,
					"reacting", ReactToChangeEvents,
				)

				if !ReactToChangeEvents {
					break
				}

				switch {
				case oldEntity.State.On() && !l.entity.State.On():
					// Light turned off via some other mechanism.
					// Transition to "off" mode.
					return lightStateOff{}, nil
				case l.userAdjustment(oldEntity, l.entity):
					// The user has adjusted the light "manually".
					// Keep the brightness and/or color temperature
					// that they set (i.e., stop adjusting those
					// ourselves):
					return l.defaultOnState(false), nil
				}
			case lightReportStatusEvent:
				slog.Info("light status",
					"light", l.target,
					"state", ls,
				)
			default:
			}
		case <-ls.tick:
			if l.entity.Attributes.Brightness == nil {
				// Unexpected. Transition to state "off":
				return lightStateOff{}, nil
			}
			oldBrightness := *l.entity.Attributes.Brightness
			t := time.Since(ls.startTime)
			newBrightnessFloat := ls.fadeCurve.Evaluate(t.Seconds())
			if newBrightnessFloat < float64(MinBrightness) {
				// Turn off light.
				_, err := l.turnOff()
				if err != nil {
					slog.Error(
						"turning light off based on fading off",
						"error", err,
					)
					continue
				}
				return lightStateOff{}, nil
			}

			newBrightness := int(newBrightnessFloat)

			if newBrightness == oldBrightness {
				// No change. Don't send a command to the light.
				slog.Debug("fading light: no change since last update",
					"light", l.target,
					"brightness", newBrightness,
				)
				continue
			}

			slog.Info("fading light to off",
				"light", l.target,
				"brightness", newBrightness,
			)

			_, err := l.turnOn(ServiceData{Brightness: newBrightness})
			if err != nil {
				slog.Error(
					"adjusting light brightness for fading off",
					"error", err,
				)
			}
			continue
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (l *Light) injectEvent(ev LightEvent) {
	timer := time.NewTimer(1 * time.Second)
	defer timer.Stop()

	select {
	case l.events <- ev:
		slog.Debug(
			"injected event",
			"light", l.target,
			"event", ev,
		)
	case <-l.done:
	case <-timer.C:
		slog.Error(
			"failed to inject event",
			"light", l.target,
			"event", ev,
		)
	}
}

type lightOnEvent struct {
}

func (_ lightOnEvent) String() string {
	return "lightOn"
}

func (l *Light) TurnOn() {
	l.injectEvent(lightOnEvent{})
}

type lightOnTemporarilyEvent struct {
	duration time.Duration
}

func (ev lightOnTemporarilyEvent) String() string {
	return fmt.Sprintf("lightOnTemporarily(duration=%s)", ev.duration)
}

func (l *Light) TurnOnTemporarily(duration time.Duration) {
	l.injectEvent(lightOnTemporarilyEvent{duration: duration})
}

type lightOffEvent struct {
}

func (_ lightOffEvent) String() string {
	return "lightOff"
}

func (l *Light) TurnOff() {
	l.injectEvent(lightOffEvent{})
}

type lightFadeOffEvent struct {
	slewDuration time.Duration
}

func (ev lightFadeOffEvent) String() string {
	return fmt.Sprintf("lightFadeOff=%s)", ev.slewDuration)
}

func (l *Light) FadeOff(slewDuration time.Duration) {
	l.injectEvent(lightFadeOffEvent{slewDuration: slewDuration})
}

type lightBrightnessStepEvent struct {
	step float64
}

func (ev lightBrightnessStepEvent) String() string {
	return fmt.Sprintf("lightBrightnessStep(step=%f)", ev.step)
}

func (l *Light) BrightnessStep(step float64) {
	l.injectEvent(lightBrightnessStepEvent{step: step})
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

func (ev lightColorStepEvent) String() string {
	return fmt.Sprintf("lightColorStep(step=%f)", ev.step)
}

func (l *Light) ColorUp(step float64) {
	l.injectEvent(lightColorStepEvent{step: step})
}

func (l *Light) ColorDown(step float64) {
	l.injectEvent(lightColorStepEvent{step: -step})
}

// UpdateBrightness updates the light to the brightness indicated by
// `sd`.
func (l *Light) UpdateBrightness(sd ServiceData) error {
	_, err := l.turnOn(sd)
	if err != nil {
		return err
	}
	return nil
}

type subscribeEntitiesRequest struct {
	websocket.BaseMessage
	EntityIDs []string `json:"entity_ids"`
}

func (l *Light) subscribeEntity() error {
	ctx, cancel := context.WithTimeout(context.TODO(), 10*time.Second)
	defer cancel()

	e := subscribeEntitiesRequest{
		BaseMessage: websocket.BaseMessage{
			Type: "subscribe_entities",
		},
		EntityIDs: []string{l.target.EntityID},
	}

	_, subscription, err := l.app.Subscribe(ctx, &e, l.stateChanged)
	if err != nil {
		return err
	}

	l.subscription = subscription

	return nil
}

type lightStateChangedEvent struct {
	msg websocket.CompressedStateChangedMessage
}

func (ev lightStateChangedEvent) String() string {
	return fmt.Sprintf("lightStateChanged(msg=%#v)", ev.msg)
}

func (l *Light) stateChanged(msg websocket.Message) {
	var scMsg websocket.CompressedStateChangedMessage
	if err := json.Unmarshal(msg.Raw, &scMsg); err != nil {
		slog.Error(
			"error unmarshaling light change event",
			"msg", string(msg.Raw),
			"error", err,
		)
		return
	}

	l.injectEvent(lightStateChangedEvent{msg: scMsg})
}

type lightReportStatusEvent struct {
}

func (_ lightReportStatusEvent) String() string {
	return "lightReportStatus"
}

func (l *Light) ReportStatus() {
	l.injectEvent(lightReportStatusEvent{})
}

// Three `state_changed` events for one light as it got subscribed to
// then I turned it off then on again:
//
//	{
//	  "id": 5,
//	  "type": "event",
//	  "event": {
//	    "a": {
//	      "light.cellar_office_ceiling_light_3_light_3": {
//	        "s": "on",
//	        "a": {
//	          "min_color_temp_kelvin": 2202,
//	          "max_color_temp_kelvin": 4000,
//	          "min_mireds": 250,
//	          "max_mireds": 454,
//	          "supported_color_modes": [
//	            "color_temp"
//	          ],
//	          "color_mode": "color_temp",
//	          "brightness": 254,
//	          "color_temp_kelvin": 4000,
//	          "color_temp": 250,
//	          "hs_color": [
//	            26.812,
//	            34.87
//	          ],
//	          "rgb_color": [
//	            255,
//	            205,
//	            166
//	          ],
//	          "xy_color": [
//	            0.421,
//	            0.364
//	          ],
//	          "off_with_transition": false,
//	          "off_brightness": null,
//	          "icon": "mdi:track-light",
//	          "friendly_name": "Cellar office overhead light 3",
//	          "supported_features": 40
//	        },
//	        "c": {
//	          "id": "01HXPQ451HS7Y1RJBXG4B6BKX7",
//	          "parent_id": null,
//	          "user_id": "c73c4aac65e944c5a4b1724a74997d19"
//	        },
//	        "lc": 1715528144.26796
//	      }
//	    }
//	  }
//	}
//
//	{
//	  "id": 5
//	  "type": "event",
//	  "event": {
//	    "c": {
//	      "light.cellar_office_ceiling_light_3_light_3": {
//	        "+": {
//	          "s": "off",
//	          "lc": 1715528422.144933,
//	          "c": {
//	            "user_id": "3959c8e9725e48a7aa65441fb6fdbf34",
//	            "id": "01HXPQCMMWPTHX3AZ9K9N2C79R"
//	          },
//	          "a": {
//	            "color_mode": null,
//	            "brightness": null,
//	            "color_temp_kelvin": null,
//	            "color_temp": null,
//	            "hs_color": null,
//	            "rgb_color": null,
//	            "xy_color": null,
//	            "off_brightness": 254
//	          }
//	        }
//	      }
//	    }
//	  },
//	}
//
//	{
//	  "id": 5
//	  "type": "event",
//	  "event": {
//	    "c": {
//	      "light.cellar_office_ceiling_light_3_light_3": {
//	        "+": {
//	          "s": "on",
//	          "lc": 1715528423.628776,
//	          "c": "01HXPQCP2RS7AFHC1R7KZDDVFB",
//	          "a": {
//	            "color_mode": "color_temp",
//	            "brightness": 254,
//	            "color_temp_kelvin": 4000,
//	            "color_temp": 250,
//	            "hs_color": [
//	              26.812,
//	              34.87
//	            ],
//	            "rgb_color": [
//	              255,
//	              205,
//	              166
//	            ],
//	            "xy_color": [
//	              0.421,
//	              0.364
//	            ],
//	            "off_brightness": null
//	          }
//	        }
//	      }
//	    }
//	  },
//	}
