package zha

import (
	"context"
	"encoding/json"
	"log"

	gaapp "saml.dev/gome-assistant/app"
	"saml.dev/gome-assistant/websocket"
)

type DeviceHandler interface {
	HandleEvent(ev Event)
}

type Handler struct {
	ctx            context.Context
	app            *gaapp.App
	deviceHandlers map[DeviceID]DeviceHandler
}

func NewHandler(ctx context.Context, app *gaapp.App) *Handler {
	return &Handler{
		ctx:            ctx,
		app:            app,
		deviceHandlers: make(map[DeviceID]DeviceHandler),
	}
}

func (h *Handler) getDeviceHandler(ctx context.Context, deviceID DeviceID) DeviceHandler {
	dh, ok := h.deviceHandlers[deviceID]
	if !ok {
		dh = NewButtonHandler(ctx, h.app, deviceID)
		h.deviceHandlers[deviceID] = dh
	}
	return dh
}

func (h *Handler) Handle(ev websocket.Event) {
	zhaEv := Event{
		BaseEvent: ev.BaseEvent,
	}
	if err := json.Unmarshal(ev.RawData, &zhaEv.Data); err != nil {
		log.Printf("unmarshalling ZHA event data %q: %v", string(ev.RawData), err)
		return
	}

	dh := h.getDeviceHandler(h.ctx, zhaEv.Data.DeviceID)
	dh.HandleEvent(zhaEv)
}
