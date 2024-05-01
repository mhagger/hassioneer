package lights

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	ga "saml.dev/gome-assistant"
	gaapp "saml.dev/gome-assistant/app"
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

func (h *Handler) getLight(target ga.Target) (*Light, bool) {
	h.lock.RLock()
	defer h.lock.RUnlock()

	dh, ok := h.lights[target]
	return dh, ok
}

func (h *Handler) AddLight(target ga.Target, name string) error {
	h.lock.Lock()
	defer h.lock.Unlock()

	l := NewLight(h.ctx, h.app, target, name, DefaultLightCurve(h.app))
	h.lights[target] = l
	return nil
}

func (h *Handler) Handle(data gaapp.EventData) {
	var ev Event
	if err := json.Unmarshal(data.RawEventJSON, &ev); err != nil {
		slog.Info(
			"error unmarshalling light event",
			"event", string(data.RawEventJSON),
			"error", err,
		)
		return
	}

	var ed EventData
	if err := json.Unmarshal(ev.Event.Data, &ed); err != nil {
		slog.Info(
			"error unmarshalling light event data",
			"event_data", string(ev.Event.Data),
			"error", err,
		)
		return
	}

	slog.Info(
		"received light event",
		"event", ev,
		"event_data", string(ev.Event.Data),
	)

	for _, target := range ed.Targets.Targets() {
		l, ok := h.getLight(target)
		if !ok {
			slog.Info(
				"unknown light; ignoring",
				"light", target,
			)
			return
		}

		switch ed.Action {
		case "light_on":
			l.TurnOn()
		case "light_on_temporarily":
			var data LightOnTemporarilyEventData
			if err := json.Unmarshal(ev.Event.Data, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.Event.Data),
					"error", err,
				)
			}
			l.TurnOnTemporarily(data.Duration.ToDuration())
		case "light_off":
			l.TurnOff()
		}
	}
}
