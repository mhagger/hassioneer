package zha

import (
	"context"
	"log"

	ga "saml.dev/gome-assistant"
)

type DeviceHandler struct {
	deviceID                                      DeviceID
	upButton, downButton, leftButton, rightButton *Button
}

func NewDeviceHandler(ctx context.Context, deviceID DeviceID) *DeviceHandler {
	dh := DeviceHandler{
		deviceID:    deviceID,
		upButton:    newButton(ctx, deviceID, "up"),
		downButton:  newButton(ctx, deviceID, "down"),
		leftButton:  newButton(ctx, deviceID, "left"),
		rightButton: newButton(ctx, deviceID, "right"),
	}
	return &dh
}

func (dh *DeviceHandler) HandleEvent(service *ga.Service, state ga.State, ev Event) {
	d := ev.Event.Data

	switch {
	// Up button:
	case d.Command == "on" && len(d.Args) == 0:
		// This event is emitted by a short click on the "up" button,
		// but also is one of the events emitted by a long click on
		// either the left or the right buttons.
		log.Printf("button_up_short")
		dh.upButton.Short(service, state)
	case d.Command == "move_with_on_off" && len(d.Args) == 2 && d.Args[0] == 0 && d.Args[1] == 83:
		log.Printf("button_up_long")
		dh.upButton.Long(service, state)

	// Down button:
	case d.Command == "off" && len(d.Args) == 0:
		log.Printf("button_down_short")
		dh.downButton.Short(service, state)
	case d.Command == "move" && len(d.Args) == 4 && d.Args[0] == 1 && d.Args[1] == 83:
		log.Printf("button_down_long")
		dh.downButton.Long(service, state)
	case d.Command == "stop" && len(d.Args) == 2:
		log.Printf("down_button_release")
		dh.downButton.Release(service, state)

	// Release of up or down button:
	case d.Command == "stop_with_on_off" && len(d.Args) == 0:
		log.Printf("up or down button released")
		dh.upButton.Release(service, state)
		dh.downButton.Release(service, state)

	// Left button:
	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 257:
		log.Printf("button_left_short")
		dh.leftButton.Short(service, state)
	case d.Command == "hold" && len(d.Args) == 2 && d.Args[0] == 3329:
		log.Printf("button_left_long")
		dh.leftButton.Long(service, state)

	// Right button:
	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 256:
		log.Printf("button_right_short")
		dh.rightButton.Short(service, state)
	case d.Command == "hold" && len(d.Args) == 2 && d.Args[0] == 3328:
		log.Printf("button_right_long")
		dh.rightButton.Long(service, state)

	// These two events are emitted as the first and (1s later) third
	// events when the left or right buttons are pressed and held. But
	// as far as I can tell, they don't indicate _which_ of those
	// buttons were being held, so they're pretty much useless (though
	// the "release" event could maybe be used to disable the
	// subsequent "on" event, so that it doesn't get confused with a
	// "button_up_short" event).
	case d.Command == "release":
		if len(d.Args) == 1 {
			log.Printf("left or right button release event; args: [%#016b]", uint16(d.Args[0]))
		} else {
			log.Printf("left or right button release event; args: %+v", d.Args)
		}
		dh.leftButton.Release(service, state)
		dh.rightButton.Release(service, state)

	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 2:
		log.Printf("spurious button press event")

	case d.Command == "checkin":
		// Uninteresting.

	case d.Command == "attribute_updated":
		// Uninteresting.

	case d.Command == "":
		// Uninteresting.

	default:
		log.Printf("unrecognized data: %+v\n", d)
	}
}
