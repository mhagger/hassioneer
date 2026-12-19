package buttons

import (
	"context"
	"log"

	gaapp "saml.dev/gome-assistant/app"

	"github.com/mhagger/hassioneer/zha"
)

// ButtonHandler handles events for an entire ZHA-based button device,
// including all of its sub-buttons (if any) like "up", "left", etc.
// It is instantiated for a device, then its handler is called for any
// ZHA events for that device.
//
// Its main job is to interpret raw `zha.Event`s as button
// interactions, including determining which sub-button was interacted
// with, and call the corresponding methods on the sub-button.
//
// The button decoding works for several Ikea Zigbee devices, but
// probably not others.
type ButtonHandler struct {
	app                                           *gaapp.App
	deviceID                                      zha.DeviceID
	upButton, downButton, leftButton, rightButton *Button
}

func NewButtonHandler(
	ctx context.Context, app *gaapp.App, deviceID zha.DeviceID,
) *ButtonHandler {
	dh := ButtonHandler{
		app:         app,
		deviceID:    deviceID,
		upButton:    newButton(ctx, app, deviceID, "up"),
		downButton:  newButton(ctx, app, deviceID, "down"),
		leftButton:  newButton(ctx, app, deviceID, "left"),
		rightButton: newButton(ctx, app, deviceID, "right"),
	}
	return &dh
}

func (dh *ButtonHandler) HandleEvent(ev zha.Event) {
	d := ev.Data

	switch {
	// Up button:
	case d.Command == "on" && len(d.Args) == 0:
		// This event is emitted by a short click on the "up" button,
		// but also is one of the events emitted by a long click on
		// either the left or the right buttons.
		dh.upButton.Short()
	case d.Command == "move_with_on_off" && len(d.Args) == 2 && d.Args[0] == 0 && d.Args[1] == 83:
		dh.upButton.Long()

	// Down button:
	case d.Command == "off" && len(d.Args) == 0:
		dh.downButton.Short()
	case d.Command == "move" && len(d.Args) == 4 && d.Args[0] == 1 && d.Args[1] == 83:
		dh.downButton.Long()
	case d.Command == "stop" && len(d.Args) == 2:
		dh.downButton.Release()

	// Release of up or down button:
	case d.Command == "stop_with_on_off" && len(d.Args) == 0:
		dh.upButton.Release()
		dh.downButton.Release()

	// Left button:
	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 257:
		dh.leftButton.Short()
	case d.Command == "hold" && len(d.Args) == 2 && d.Args[0] == 3329:
		dh.leftButton.Long()

	// Right button:
	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 256:
		dh.rightButton.Short()
	case d.Command == "hold" && len(d.Args) == 2 && d.Args[0] == 3328:
		dh.rightButton.Long()

	// These two events are emitted as the first and (1s later) third
	// events when the left or right buttons are pressed and held. But
	// as far as I can tell, they don't indicate _which_ of those
	// buttons were being held, so they're pretty much useless (though
	// the "release" event could maybe be used to disable the
	// subsequent "on" event, so that it doesn't get confused with a
	// "button_up_short" event).
	case d.Command == "release":
		dh.leftButton.Release()
		dh.rightButton.Release()

	case d.Command == "press" && len(d.Args) == 3 && d.Args[0] == 2:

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
