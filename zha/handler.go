package zha

import (
	"context"
	"encoding/json"
	"log"

	gaapp "saml.dev/gome-assistant/app"
	"saml.dev/gome-assistant/websocket"
)

// DeviceHandler handles ZHA events.
type DeviceHandler interface {
	HandleEvent(ev Event)
}

// FallbackHandler returns a device handler that can be used for the
// specified event (whose device doesn't yet have a handler). If the
// return value is non-nil, then it is recorded for future use for the
// same device. Note that this function is called while holding the
// `Handler` lock, so it must complete promptly and mustn't interact
// with the handler.
type FallbackHandler func(ev Event) DeviceHandler

type Handler struct {
	ctx             context.Context
	app             *gaapp.App
	deviceHandlers  map[DeviceID]DeviceHandler
	fallbackHandler FallbackHandler
}

func NewHandler(
	ctx context.Context, app *gaapp.App, fallbackHandler FallbackHandler,
) *Handler {
	return &Handler{
		ctx:             ctx,
		app:             app,
		deviceHandlers:  make(map[DeviceID]DeviceHandler),
		fallbackHandler: fallbackHandler,
	}
}

func (h *Handler) getDeviceHandler(ev Event) DeviceHandler {
	deviceID := ev.Data.DeviceID

	if dh, ok := h.deviceHandlers[deviceID]; ok {
		return dh
	}

	if dh := h.fallbackHandler(ev); dh != nil {
		h.deviceHandlers[deviceID] = dh
		return dh
	}

	return nil
}

func (h *Handler) Handle(ev websocket.Event) {
	zhaEv := Event{
		BaseEvent: ev.BaseEvent,
	}
	if err := json.Unmarshal(ev.RawData, &zhaEv.Data); err != nil {
		log.Printf("unmarshalling ZHA event data %q: %v", string(ev.RawData), err)
		return
	}

	if dh := h.getDeviceHandler(zhaEv); dh != nil {
		dh.HandleEvent(zhaEv)
	}
}
