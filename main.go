package main

import (
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"

	ga "saml.dev/gome-assistant"
)

func main() {
	app, err := ga.NewApp(ga.NewAppRequest{
		IpAddress:        "192.168.69.183",
		HAAuthToken:      HAAuthToken,
		HomeZoneEntityId: "zone.home",
	})
	if err != nil {
		slog.Error("Error connecting to HASS:", "error", err)
		os.Exit(1)
	}

	defer app.Cleanup()

	app.RegisterEventListeners(
		ga.
			NewEventListener().
			EventTypes("zha_event").
			Call(onZHAEvent).
			Build(),
	)

	app.Start()
}

type ZHAEvent struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Event struct {
		EventType string `json:"event_type"`
		Data      struct {
			ClusterID  int64  `json:"cluster_id"`
			DeviceID   string `json:"device_id"`
			DeviceIEEE string `json:"device_ieee"`
			EndpointID int64  `json:"endpoint_id"`

			Command string  `json:"command"`
			Args    []int64 `json:"args"`

			Params struct {
				MoveMode        int64 `json:"move_mode"`
				OptionsMask     int64 `json:"options_mask"`
				OptionsOverride int64 `json:"options_override"`
				Rate            int64 `json:"rate"`
			} `json:"params"`
			UniqueID string `json:"unique_id"`
		} `json:"data"`
		Origin    string `json:"origin"`
		TimeFired string `json:"time_fired"`
		Context   struct {
			ID       string  `json:"id"`
			ParentID *string `json:"parent_id"`
			UserID   *string `json:"user_id"`
		} `json:"context"`
	} `json:"event"`
}

type ZHADeviceHandler struct {
	deviceID string
}

func (h *ZHADeviceHandler) HandleEvent(service *ga.Service, state ga.State, ev ZHAEvent) {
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

func onZHAEvent(service *ga.Service, state ga.State, data ga.EventData) {
	var ev ZHAEvent
	json.Unmarshal(data.RawEventJSON, &ev)
	if false {
		fmt.Fprintf(
			os.Stderr, "%s %+v\n",
			time.Now().UTC().Format("15:04:05.999999999Z"), ev.Event.Data,
		)
	}

	h := ZHADeviceHandler{ev.Event.Data.DeviceID}
	h.HandleEvent(service, state, ev)

}
