package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	ga "saml.dev/gome-assistant"

	"github.com/mhagger/ha-kaiserty/zha"
)

func main() {
	var ctx context.Context
	if false {
		var cancel context.CancelFunc
		ctx, cancel = signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer cancel()
	} else {
		ctx = context.Background()
	}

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

	zh := zha.NewHandler(ctx)

	app.RegisterEventListeners(
		ga.
			NewEventListener().
			EventTypes("zha_event").
			Call(zh.Handle).
			Build(),
	)

	app.Start()
}
