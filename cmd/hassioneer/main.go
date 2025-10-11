package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
	gaapp "saml.dev/gome-assistant/app"

	"github.com/mhagger/hassioneer"
	"github.com/mhagger/hassioneer/buttons"
	"github.com/mhagger/hassioneer/lights"
	"github.com/mhagger/hassioneer/options"
)

type Options struct {
	hassioneer.LogOptions
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	var opts Options
	if err := options.Read(&opts); err != nil {
		slog.Error("error reading options", "err", err)
	}

	slog.Debug("options read", "options", opts)

	hassioneer.ConfigureSlog(opts.LogOptions)

	config, err := hassioneer.GetAppConfig()
	if err != nil {
		slog.Error("error determining app configuration", "err", err)
		os.Exit(1)
	}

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
