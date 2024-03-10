package zha

import (
	"log"

	ga "saml.dev/gome-assistant"
)

type DeviceHandler struct {
	deviceID DeviceID
}

func NewDeviceHandler(deviceID DeviceID) *DeviceHandler {
	dh := DeviceHandler{
		deviceID: deviceID,
	}
	return &dh
}

func (dh *DeviceHandler) HandleEvent(service *ga.Service, state ga.State, ev Event) {
	d := ev.Event.Data

	fire := func(action string) {
		service.Event.Fire(
			"ahb_controller_event",
			map[string]any{
				"action":     action,
				"controller": d.DeviceID,
			},
		)
	}

	switch {
	// Up button:
	case d.Command == "on" && len(d.Args) == 0:
		// This event is emitted by a short click on the "up" button,
		// but also is one of the events emitted by a long click on
		// either the left or the right buttons.
		log.Printf("button_up_short")
		fire("button_up_short")
	case d.Command == "move_with_on_off" && len(d.Args) == 2 && d.Args[0] == 0 && d.Args[1] == 83:
		log.Printf("button_up_long")
		fire("button_up_long")

	// Down button:
	case d.Command == "off" && len(d.Args) == 0:
		log.Printf("button_down_short")
		fire("button_down_short")
	case d.Command == "move" && len(d.Args) == 4 && d.Args[0] == 1 && d.Args[1] == 83:
		log.Printf("button_down_long")
		fire("button_down_long")
	case d.Command == "stop" && len(d.Args) == 2:
		log.Printf("down_button_release")
		fire("button_down_release")

	// Release of up or down button:
	case d.Command == "stop_with_on_off" && len(d.Args) == 0:
		log.Printf("up or down button released")
		fire("button_up_release")
		fire("button_down_release")

	// Left button:
	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 257:
		log.Printf("button_left_short")
		fire("button_left_short")
	case d.Command == "hold" && len(d.Args) == 2 && d.Args[0] == 3329:
		log.Printf("button_left_long")
		fire("button_left_long")

	// Right button:
	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 256:
		log.Printf("button_right_short")
		fire("button_right_short")
	case d.Command == "hold" && len(d.Args) == 2 && d.Args[0] == 3328:
		log.Printf("button_right_long")
		fire("button_right_long")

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
		fire("button_left_release")
		fire("button_right_release")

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
