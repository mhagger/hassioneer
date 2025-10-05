package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
	"gopkg.in/yaml.v2"
	ga "saml.dev/gome-assistant"
	gaapp "saml.dev/gome-assistant/app"

	"github.com/mhagger/hassioneer/lights"
	"github.com/mhagger/hassioneer/zha"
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

	options, err := readOptions()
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

	if err := initializeButtonsHandler(ctx, app); err != nil {
		slog.Error("error initializing button handler", "err", err)
	}

	if err := initializeLightsHandler(ctx, app); err != nil {
		slog.Error("error initializing light handler", "err", err)
	}

	if err := eg.Wait(); err != nil {
		slog.Error("Error returned by application", "error", err)
	}
}

// initializeButtonsHandler creates and registers a handler that
// listens for `zha_event`s that look like they come from buttons, and
// converts them into `ahb_controller_event`s with actions
// `button_$name_$action`, where the name is `up`, `down`, `left`, or
// `right` and the action is `short`, `single`, `double`, `long`,
// `repeat`, or `release`.
func initializeButtonsHandler(ctx context.Context, app *gaapp.App) error {
	// The `buttonOptions` are currently ignored. The button handler
	// just reacts to any ZHA events that looks like buttons.
	var buttonsOptions ButtonsOptions
	if err := readOwnOptions("buttons.yaml", &buttonsOptions); err != nil {
		return fmt.Errorf("reading button options: %w", err)
	}
	slog.Info("button options read", "options", buttonsOptions)

	zh := zha.NewHandler(ctx, app)
	app.RegisterEventListener(
		gaapp.
			NewEventListener().
			EventTypes("zha_event").
			Call(zh.Handle).
			Build(),
	)

	return nil
}

// initializeLightsHandler creates and registers a handler that
// listens for `ahb_target_event`s for configured lights, and controls
// the light accordingly. The supported event actions are `light_on`,
// `light_on_temporarily`, `light_off`, `light_brightness_up`,
// `light_brightness_down`, `light_color_up`, or `light_color_down`.
func initializeLightsHandler(ctx context.Context, app *gaapp.App) error {
	var lightsOptions LightsOptions
	if err := readOwnOptions("lights.yaml", &lightsOptions); err != nil {
		return fmt.Errorf("reading light options: %w", err)
	}
	slog.Info("light options read", "options", lightsOptions)

	lightCurves := make(map[string]lights.LightCurve)
	elevationer := lights.NewLocation(app.State.Latitude(), app.State.Longitude())
	for name, lco := range lightsOptions.LightCurves {
		lc, err := lco.makeLightCurve(elevationer)
		if err != nil {
			slog.Error(
				"invalid light curve options; using constant brightness",
				"name", name,
				"light_curve_options", lco,
			)
			lc = lights.DefaultServiceData
		}
		lightCurves[name] = lc
	}

	lh := lights.NewHandler(ctx, app)
	for _, light := range lightsOptions.Lights {
		lc, ok := lightCurves[light.LightCurve]
		if !ok {
			slog.Error(
				"invalid light curve for light",
				"light", light,
				"light_curve", light.LightCurve,
			)
		}
		if err := lh.AddLight(
			ga.EntityTarget(light.EntityID), light.AutoOff, light.DimToOff, lc,
		); err != nil {
			slog.Warn(
				"could not add light",
				"light", light,
				"error", err,
			)
		}
	}

	app.RegisterEventListener(
		gaapp.
			NewEventListener().
			EventTypes("ahb_target_event").
			Call(lh.Handle).
			Build(),
	)

	return nil
}

type Options struct {
	LogLevel *slog.Level `json:"loglevel,omitempty"`
}

// readOptions reads the add-on's options, which are initialized from
// the `options` field of `config.yaml` and changeable via the
// add-on's "Configuration" tab. Home Assistant puts them in
// `/data/options.json` for us in JSON format.
func readOptions() (Options, error) {
	f, err := os.Open("/data/options.json")
	if err != nil {
		return Options{}, err
	}
	defer f.Close()

	decoder := json.NewDecoder(f)
	var options Options
	if err := decoder.Decode(&options); err != nil {
		return Options{}, err
	}

	return options, nil
}

type ButtonsOptions struct {
	Buttons []Button `yaml:"buttons"`
}

type LightsOptions struct {
	LightCurves map[string]LightCurveOptions `yaml:"light_curves"`
	Lights      []Light                      `yaml:"lights"`
}

type Button struct {
	Name     string `yaml:"name"`
	DeviceID string `yaml:"device_id"`
}

// Example config:
//
// > stairs:
// > - type: solar_elevation
// >   daytime: manual
// >   interpolation:
// >   - elevation: -10
// >     brightness: 0.2
// >     color_temp: 2202
// >   - elevation: 20
// >     brightness: 1
// >     color_temp: 4000
type LightCurveOptions struct {
	// Type can only be "solar_elevation".
	Type string `yaml:"type"`

	// Daytime can be:
	//	* "auto" — light turns on and off normally, including via motion sensors.
	//	* "manual" — light ignores motion sensors but can be turned on manually.
	//
	// Default is "auto".
	Daytime string `yaml:"daytime"`

	InterpolationPoints []InterpolationPointOption `yaml:"interpolation"`
}

func (lco LightCurveOptions) makeLightCurve(
	elevationer lights.Elevationer,
) (lights.LightCurve, error) {
	ips := make([]lights.InterpolationPoint, 0, len(lco.InterpolationPoints)+2)

	// FIXME: add sanity checks.

	if len(lco.InterpolationPoints) == 0 {
		return lights.DefaultServiceData, nil
	}

	for _, p := range lco.InterpolationPoints {
		ips = append(
			ips,
			lights.InterpolationPoint{
				Elevation:   p.Elevation,
				ServiceData: p.ServiceData(),
			},
		)
	}

	return lights.NewInterpolatedLightCurve(elevationer, ips, lco.Daytime == "manual"), nil
}

// Example config:
//
// > - elevation: -10
// >   brightness: 0.2
// >   color_temp: 2202
type InterpolationPointOption struct {
	Elevation  float64 `yaml:"elevation"`
	Brightness float64 `yaml:"brightness"`
	ColorTemp  float64 `yaml:"color_temp"`
}

// ServiceData returns the `ServiceData` value corresponding to
// `ipo`'s brightness and color temperature.
func (ipo InterpolationPointOption) ServiceData() lights.ServiceData {
	return lights.NewServiceData(ipo.Brightness, ipo.ColorTemp)
}

type Light struct {
	EntityID   string        `yaml:"entity_id"`
	LightCurve string        `yaml:"light_curve"`
	AutoOff    time.Duration `yaml:"auto_off"`
	DimToOff   bool          `yaml:"dim_to_off"`
}

// readOwnOptions reads self-managed options of the add-on from the
// `addon_config` in `/config`. The first argument is the filename
// relative to that path.
func readOwnOptions(filename string, v any) error {
	path := filepath.Join("/config", filename)
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening config file '%s': %w", path, err)
	}
	defer f.Close()

	decoder := yaml.NewDecoder(f)
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("parsing YAML options '%s': %w", path, err)
	}

	return nil
}
