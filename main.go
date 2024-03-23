package main

import (
	"context"
	"fmt"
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

	config := ga.NewAppConfig{
		HomeZoneEntityId: "zone.home",
	}

	haHost := ""
	if v, ok := os.LookupEnv("HOMEASSISTANT_HOST"); ok {
		haHost = v
	}

	haPort := ""
	if v, ok := os.LookupEnv("HOMEASSISTANT_PORT"); ok {
		haPort = v
	}

	prefix := "/api"

	// Deduce the environment based on whether `SUPERVISOR_TOKEN` is
	// set in the environment:
	if v, ok := os.LookupEnv("SUPERVISOR_TOKEN"); ok {
		// When `SUPERVISOR_TOKEN` is set, we're probably running from
		// within a supervised container. In that case, there is a
		// proxy running at the following URIs:
		if haHost == "" {
			haHost = "supervisor"
		}
		prefix = "/core/api"
		config.HAAuthToken = v
	} else if v, ok := os.LookupEnv("HOMEASSISTANT_AUTH_TOKEN"); ok {
		if haHost == "" {
			haHost = "homeassistant.local"
		}
		if haPort == "" {
			haPort = "8123"
		}
		config.HAAuthToken = v
	} else {
		slog.Error("Either SUPERVISOR_TOKEN or HOMEASSISTANT_AUTH_TOKEN must be set")
		os.Exit(1)
	}

	if haPort != "" {
		config.RESTBaseURI = fmt.Sprintf("http://%s:%s%s", haHost, haPort, prefix)
		config.WebsocketURI = fmt.Sprintf("ws://%s:%s%s/websocket", haHost, haPort, prefix)
	} else {
		config.RESTBaseURI = fmt.Sprintf("http://%s%s", haHost, prefix)
		config.WebsocketURI = fmt.Sprintf("ws://%s%s/websocket", haHost, prefix)
	}

	app, err := ga.NewAppFromConfig(config)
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
