package zha

import (
	"encoding/json"
	"log"

	ga "saml.dev/gome-assistant"
)

type Handler struct {
	deviceHandlers map[DeviceID]*DeviceHandler
}

func NewHandler() *Handler {
	return &Handler{
		deviceHandlers: make(map[DeviceID]*DeviceHandler),
	}
}

func (h *Handler) getDeviceHandler(deviceID DeviceID) *DeviceHandler {
	dh, ok := h.deviceHandlers[deviceID]
	if !ok {
		dh = NewDeviceHandler(deviceID)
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

	dh := h.getDeviceHandler(ev.Event.Data.DeviceID)
	dh.HandleEvent(service, state, ev)

}
