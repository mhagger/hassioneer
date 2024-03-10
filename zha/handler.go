package zha

import (
	"context"
	"encoding/json"
	"log"

	ga "saml.dev/gome-assistant"
)

type Handler struct {
	ctx            context.Context
	deviceHandlers map[DeviceID]*DeviceHandler
}

func NewHandler(ctx context.Context) *Handler {
	return &Handler{
		ctx:            ctx,
		deviceHandlers: make(map[DeviceID]*DeviceHandler),
	}
}

func (h *Handler) getDeviceHandler(ctx context.Context, deviceID DeviceID) *DeviceHandler {
	dh, ok := h.deviceHandlers[deviceID]
	if !ok {
		dh = NewDeviceHandler(ctx, deviceID)
		h.deviceHandlers[deviceID] = dh
	}
	return dh
}

func (h *Handler) Handle(service *ga.Service, state ga.State, data ga.EventData) {
	var ev Event
	if err := json.Unmarshal(data.RawEventJSON, &ev); err != nil {
		log.Printf("unmarshalling ZHA event data %q: %v", string(data.RawEventJSON), err)
		return
	}

	dh := h.getDeviceHandler(h.ctx, ev.Event.Data.DeviceID)
	dh.HandleEvent(service, state, ev)

}
