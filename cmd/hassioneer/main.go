package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
	gaapp "saml.dev/gome-assistant/app"

	"github.com/mhagger/hassioneer/buttons"
	"github.com/mhagger/hassioneer/lights"
	"github.com/mhagger/hassioneer/options"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	config := gaapp.NewAppConfig{
		HomeZoneEntityID: "zone.home",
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

	options, err := options.Read()
	if err != nil {
		slog.Error("error reading options", "path", "/data/options.json", "err", err)
	}

	slog.Info("options read", "options", options)

	wd, err := os.Getwd()
	if err == nil {
		slog.Info("current directory", "path", wd)
	}

	logOptions := slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key != slog.TimeKey {
				return a
			}
			t := a.Value.Time()
			a.Value = slog.StringValue(t.Format("2006-01-02T15:04:05.999999Z07:00"))
			return a
		},
	}
	if options.LogLevel == nil {
		logOptions.Level = slog.LevelDebug
	} else {
		logOptions.Level = options.LogLevel
	}
	logHandler := slog.NewTextHandler(
		os.Stderr, &logOptions,
	)
	slog.SetDefault(slog.New(logHandler))

	connectCtx, connectCancel := context.WithTimeout(ctx, 3*time.Second)
	defer connectCancel()
	app, err := gaapp.NewAppFromConfig(connectCtx, config)
	if err != nil {
		slog.Error("error connecting to HASS", "err", err)
		os.Exit(1)
	}

	defer app.Close()

	var eg errgroup.Group
	eg.Go(func() error {
		return app.Start(ctx)
	})

	<-app.Ready()

	if err := buttons.InitializeHandler(ctx, app); err != nil {
		slog.Error("error initializing button handler", "err", err)
	}

	if err := lights.InitializeHandler(ctx, app); err != nil {
		slog.Error("error initializing light handler", "err", err)
	}

	if err := eg.Wait(); err != nil {
		slog.Error("Error returned by application", "error", err)
	}
}
