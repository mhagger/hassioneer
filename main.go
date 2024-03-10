package main

import (
	"log/slog"
	"os"

	"github.com/mhagger/ha-kaiserty/zha"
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

	zh := zha.NewHandler()

	app.RegisterEventListeners(
		ga.
			NewEventListener().
			EventTypes("zha_event").
			Call(zh.Handle).
			Build(),
	)

	app.Start()
}
