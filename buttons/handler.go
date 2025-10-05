package buttons

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/mhagger/hassioneer/options"
	"github.com/mhagger/hassioneer/zha"
	gaapp "saml.dev/gome-assistant/app"
)

type ButtonsOptions struct {
	Buttons []Button `yaml:"buttons"`
}

type ButtonOptions struct {
	Name     string `yaml:"name"`
	DeviceID string `yaml:"device_id"`
}

// InitializeHandler creates and registers a handler that listens for
// `zha_event`s that look like they come from buttons, and converts
// them into `ahb_controller_event`s with actions
// `button_$name_$action`, where the name is `up`, `down`, `left`, or
// `right` and the action is `short`, `single`, `double`, `long`,
// `repeat`, or `release`.
func InitializeHandler(ctx context.Context, app *gaapp.App) error {
	// The `buttonOptions` are currently ignored. The button handler
	// just reacts to any ZHA events that looks like buttons.
	var buttonsOptions ButtonsOptions
	if err := options.ReadOwn("buttons.yaml", &buttonsOptions); err != nil {
		return fmt.Errorf("reading button options: %w", err)
	}
	slog.Info("button options read", "options", buttonsOptions)

	zh := zha.NewHandler(
		ctx, app,
		func(ev zha.Event) zha.DeviceHandler {
			// Just assume that all ZHA devices are buttons. This is
			// obviously very questionable.
			return NewButtonHandler(ctx, app, ev.Data.DeviceID)
		},
	)
	app.RegisterEventListener(
		gaapp.
			NewEventListener().
			EventTypes("zha_event").
			Call(zh.Handle).
			Build(),
	)

	return nil
}
