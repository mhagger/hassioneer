package zha

import (
	"fmt"

	ga "saml.dev/gome-assistant"
)

type Action string

type Button struct {
	deviceID      DeviceID
	shortAction   Action
	longAction    Action
	releaseAction Action
}

func newButton(deviceID DeviceID, name string) *Button {
	return &Button{
		deviceID:      deviceID,
		shortAction:   Action(fmt.Sprintf("button_%s_short", name)),
		longAction:    Action(fmt.Sprintf("button_%s_long", name)),
		releaseAction: Action(fmt.Sprintf("button_%s_release", name)),
	}
}

func (b *Button) fireAction(service *ga.Service, state ga.State, action Action) {
	service.Event.Fire(
		"ahb_controller_event",
		map[string]any{
			"action":     action,
			"controller": b.deviceID,
		},
	)
}

func (b *Button) Short(service *ga.Service, state ga.State) {
	b.fireAction(service, state, b.shortAction)
}

func (b *Button) Long(service *ga.Service, state ga.State) {
	b.fireAction(service, state, b.longAction)
}

func (b *Button) Release(service *ga.Service, state ga.State) {
	b.fireAction(service, state, b.releaseAction)
}
