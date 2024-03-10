package zha

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	ga "saml.dev/gome-assistant"
)

type Handler struct {
}

func NewHandler() *Handler {
	return &Handler{}
}

func (h *Handler) Handle(service *ga.Service, state ga.State, data ga.EventData) {
	var ev Event
	json.Unmarshal(data.RawEventJSON, &ev)
	if false {
		fmt.Fprintf(
			os.Stderr, "%s %+v\n",
			time.Now().UTC().Format("15:04:05.999999999Z"), ev.Event.Data,
		)
	}

	dh := NewDeviceHandler(ev.Event.Data.DeviceID)
	dh.HandleEvent(service, state, ev)

}
