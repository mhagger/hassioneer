package zha

import (
	"context"
	"encoding/json"
	"log"

	gaapp "saml.dev/gome-assistant/app"
)

type Handler struct {
	ctx            context.Context
	app            *gaapp.App
	deviceHandlers map[DeviceID]*DeviceHandler
}

func NewHandler(ctx context.Context, app *gaapp.App) *Handler {
	return &Handler{
		ctx:            ctx,
		app:            app,
		deviceHandlers: make(map[DeviceID]*DeviceHandler),
	}
}

func (h *Handler) getDeviceHandler(ctx context.Context, deviceID DeviceID) *DeviceHandler {
	dh, ok := h.deviceHandlers[deviceID]
	if !ok {
		dh = NewDeviceHandler(ctx, h.app, deviceID)
		h.deviceHandlers[deviceID] = dh
	}
	return dh
}

func (h *Handler) Handle(data gaapp.EventData) {
	var ev Event
	if err := json.Unmarshal(data.RawEventJSON, &ev); err != nil {
		log.Printf("unmarshalling ZHA event data %q: %v", string(data.RawEventJSON), err)
		return
	}

	dh := h.getDeviceHandler(h.ctx, ev.Event.Data.DeviceID)
	dh.HandleEvent(ev)
}
