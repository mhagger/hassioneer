package lights

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	ga "saml.dev/gome-assistant"
	gaapp "saml.dev/gome-assistant/app"
	"saml.dev/gome-assistant/websocket"
)

type Handler struct {
	ctx context.Context
	app *gaapp.App

	lock   sync.RWMutex
	lights map[ga.Target]*Light
}

func NewHandler(ctx context.Context, app *gaapp.App) *Handler {
	return &Handler{
		ctx:    ctx,
		app:    app,
		lights: make(map[ga.Target]*Light),
	}
}

// resolveLight resolves `target`, which might be a group, into the
// individual light entities that it encompasses.
func (h *Handler) resolveLight(target ga.Target) ([]ga.Target, error) {
	var targets []ga.Target
	if target.DeviceID != "" {
		targets = append(targets, ga.DeviceTarget(target.DeviceID))
	}
	if target.EntityID != "" {
		slog.Debug("Resolving entity", "entity", target.EntityID)
		state, err := h.app.State.Get(target.EntityID)
		if err != nil {
			return nil, fmt.Errorf("getting state of entity %s: %w", target.EntityID, err)
		}
		if true {
			b, err := json.Marshal(state)
			if err != nil {
				panic(err)
			}
			slog.Info(
				"Entity state",
				"entity", target.EntityID,
				"state", state,
				"json", string(b),
			)
		}
		if entityIDs, ok := state.Attributes["entity_id"].([]any); ok {
			for _, entityIDAny := range entityIDs {
				if entityID, ok := entityIDAny.(string); ok {
					slog.Debug(
						"Resolved to",
						"entity", target.EntityID,
						"subentity", entityID,
					)
					targets = append(targets, ga.EntityTarget(entityID))
				}
			}
		} else {
			slog.Debug("Using directly", "entity", target.EntityID)
			targets = append(targets, ga.EntityTarget(target.EntityID))
		}
	}

	return targets, nil
}

func (h *Handler) getLight(target ga.Target) (*Light, bool) {
	h.lock.RLock()
	defer h.lock.RUnlock()

	dh, ok := h.lights[target]
	return dh, ok
}

func (h *Handler) getAllLights() []*Light {
	h.lock.RLock()
	defer h.lock.RUnlock()

	lights := make([]*Light, 0, len(h.lights))
	for _, l := range h.lights {
		lights = append(lights, l)
	}
	return lights
}

func (h *Handler) AddLight(
	target ga.Target, autoOff time.Duration, dimToOff bool, lc LightCurve,
) error {
	targets, err := h.resolveLight(target)
	if err != nil {
		return fmt.Errorf("resolving light target '%s': %w", target, err)
	}

	h.lock.Lock()
	defer h.lock.Unlock()

	for _, t := range targets {
		if _, ok := h.lights[t]; ok {
			slog.Warn("light already specified; ignored", "target", t)
			continue
		}
		l, err := NewLight(h.ctx, h.app, t, autoOff, dimToOff, lc)
		if err != nil {
			slog.Error("Error preparing to manage light", "target", t, "error", err)
			continue
		}
		h.lights[t] = l
		slog.Info("Managing light", "light", t)
	}

	return nil
}

func (h *Handler) Handle(ev websocket.Event) {
	var ed EventData
	if err := json.Unmarshal(ev.RawData, &ed); err != nil {
		slog.Info(
			"error unmarshalling light event data",
			"event_data", string(ev.RawData),
			"error", err,
		)
		return
	}

	slog.Info(
		"received light event",
		"event", ev,
		"event_data", string(ev.RawData),
	)

	if ed.Action == "light_report_status" {
		lights := h.getAllLights()
		for _, l := range lights {
			l.ReportStatus()
		}
		return
	}

	var lights []*Light
	for _, target := range ed.Targets.Targets() {
		ts, err := h.resolveLight(target)
		if err != nil {
			slog.Warn(
				"Error resolving light target; ignoring",
				"target", target,
				"error", err,
			)
			continue
		}

		for _, t := range ts {
			l, ok := h.getLight(t)
			if !ok {
				slog.Info(
					"unknown light; ignoring",
					"light", t,
				)
				continue
			}

			slog.Info("event for light", "action", ed.Action, "target", t)
			lights = append(lights, l)
		}
	}

	for _, l := range lights {
		switch ed.Action {
		case "light_on":
			l.TurnOn()
		case "light_on_temporarily":
			var data LightOnTemporarilyEventData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.TurnOnTemporarily(data.Duration.ToDuration())
		case "light_off":
			l.TurnOff()
		case "light_brightness_up":
			var data LightBrightnessChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.BrightnessUp(data.Step)
		case "light_brightness_down":
			var data LightBrightnessChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.BrightnessDown(data.Step)
		case "light_color_up":
			var data LightColorChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.ColorUp(data.Step)
		case "light_color_down":
			var data LightColorChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.ColorDown(data.Step)
		}
	}
}
