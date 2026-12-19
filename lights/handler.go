package lights

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/mhagger/hassioneer/options"
	ga "saml.dev/gome-assistant"
	gaapp "saml.dev/gome-assistant/app"
	"saml.dev/gome-assistant/websocket"
)

type LightsOptions struct {
	LightCurves map[string]LightCurveOptions `yaml:"light_curves"`
	Lights      []LightOptions               `yaml:"lights"`
}

// Example config:
//
// > stairs:
// > - type: solar_elevation
// >   daytime: manual
// >   interpolation:
// >   - elevation: -10
// >     brightness: 0.2
// >     color_temp_kelvin: 2202
// >   - elevation: 20
// >     brightness: 1
// >     color_temp_kelvin: 4000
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

func (lco LightCurveOptions) makeLightCurve(elevationer Elevationer) (LightCurve, error) {
	ips := make([]InterpolationPoint, 0, len(lco.InterpolationPoints)+2)

	// FIXME: add sanity checks.

	if len(lco.InterpolationPoints) == 0 {
		return DefaultLightCurve, nil
	}

	for _, p := range lco.InterpolationPoints {
		ips = append(
			ips,
			InterpolationPoint{
				Elevation:   p.Elevation,
				ServiceData: p.ServiceData(),
			},
		)
	}

	return NewInterpolatedLightCurve(elevationer, ips, lco.Daytime == "manual"), nil
}

// Example config:
//
// > - elevation: -10
// >   brightness: 0.2
// >   color_temp_kelvin: 2202
type InterpolationPointOption struct {
	Elevation       float64 `yaml:"elevation"`
	Brightness      float64 `yaml:"brightness"`
	ColorTempKelvin float64 `yaml:"color_temp_kelvin"`
}

// ServiceData returns the `ServiceData` value corresponding to
// `ipo`'s brightness and color temperature.
func (ipo InterpolationPointOption) ServiceData() ServiceData {
	return NewServiceData(ipo.Brightness, ipo.ColorTempKelvin)
}

type LightOptions struct {
	EntityID   string        `yaml:"entity_id"`
	LightCurve string        `yaml:"light_curve"`
	AutoOff    time.Duration `yaml:"auto_off"`
	DimToOff   bool          `yaml:"dim_to_off"`
}

// InitializeHandler creates and registers a handler that listens for
// `ahb_target_event`s for configured lights, and controls the light
// accordingly. The supported event actions are `light_on`,
// `light_on_temporarily`, `light_off`, `light_brightness_up`,
// `light_brightness_down`, `light_color_up`, or `light_color_down`.
func InitializeHandler(ctx context.Context, app *gaapp.App) error {
	var lightsOptions LightsOptions
	if err := options.ReadOwn("lights.yaml", &lightsOptions); err != nil {
		return fmt.Errorf("reading light options: %w", err)
	}
	slog.Info("light options read", "options", lightsOptions)

	lightCurves := make(map[string]LightCurve)
	elevationer := NewLocation(app.State.Latitude(), app.State.Longitude())
	for name, lco := range lightsOptions.LightCurves {
		lc, err := lco.makeLightCurve(elevationer)
		if err != nil {
			slog.Error(
				"invalid light curve options; using constant brightness",
				"name", name,
				"light_curve_options", lco,
			)
			lc = DefaultLightCurve
		}
		lightCurves[name] = lc
	}

	lh := NewHandler(ctx, app)
	for _, light := range lightsOptions.Lights {
		lc, ok := lightCurves[light.LightCurve]
		if !ok {
			slog.Error(
				"invalid light curve for light; using default",
				"light", light,
				"light_curve", light.LightCurve,
			)
			lc = DefaultLightCurve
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

type Handler struct {
	ctx context.Context
	app *gaapp.App

	lock   sync.RWMutex
	lights map[ga.Target]*Light
}

func NewHandler(ctx context.Context, app *gaapp.App) *Handler {
	return &Handler{
		ctx:    ctx,
		app:    app,
		lights: make(map[ga.Target]*Light),
	}
}

// resolveLight resolves `target`, which might be a group, into the
// individual light entities that it encompasses.
func (h *Handler) resolveLight(target ga.Target) ([]ga.Target, error) {
	var targets []ga.Target
	if target.DeviceID != "" {
		targets = append(targets, ga.DeviceTarget(target.DeviceID))
	}
	if target.EntityID != "" {
		slog.Debug("Resolving entity", "entity", target.EntityID)
		state, err := h.app.State.Get(target.EntityID)
		if err != nil {
			return nil, fmt.Errorf("getting state of entity %s: %w", target.EntityID, err)
		}
		if true {
			b, err := json.Marshal(state)
			if err != nil {
				panic(err)
			}
			slog.Info(
				"Entity state",
				"entity", target.EntityID,
				"state", state,
				"json", string(b),
			)
		}
		if entityIDs, ok := state.Attributes["entity_id"].([]any); ok {
			for _, entityIDAny := range entityIDs {
				if entityID, ok := entityIDAny.(string); ok {
					slog.Debug(
						"Resolved to",
						"entity", target.EntityID,
						"subentity", entityID,
					)
					targets = append(targets, ga.EntityTarget(entityID))
				}
			}
		} else {
			slog.Debug("Using directly", "entity", target.EntityID)
			targets = append(targets, ga.EntityTarget(target.EntityID))
		}
	}

	return targets, nil
}

func (h *Handler) getLight(target ga.Target) (*Light, bool) {
	h.lock.RLock()
	defer h.lock.RUnlock()

	dh, ok := h.lights[target]
	return dh, ok
}

func (h *Handler) getAllLights() []*Light {
	h.lock.RLock()
	defer h.lock.RUnlock()

	lights := make([]*Light, 0, len(h.lights))
	for _, l := range h.lights {
		lights = append(lights, l)
	}
	return lights
}

// AddLight adds a light, or a group of lights, to the handler.
func (h *Handler) AddLight(
	target ga.Target, autoOff time.Duration, dimToOff bool, lc LightCurve,
) error {
	targets, err := h.resolveLight(target)
	if err != nil {
		return fmt.Errorf("resolving light target '%s': %w", target, err)
	}

	h.lock.Lock()
	defer h.lock.Unlock()

	for _, t := range targets {
		if _, ok := h.lights[t]; ok {
			slog.Warn("light already specified; ignored", "target", t)
			continue
		}
		l, err := NewLight(h.ctx, h.app, t, autoOff, dimToOff, lc)
		if err != nil {
			slog.Error("Error preparing to manage light", "target", t, "error", err)
			continue
		}
		h.lights[t] = l
		slog.Info("Managing light", "light", t)
	}

	return nil
}

func (h *Handler) Handle(ev websocket.Event) {
	var ed EventData
	if err := json.Unmarshal(ev.RawData, &ed); err != nil {
		slog.Info(
			"error unmarshalling light event data",
			"event_data", string(ev.RawData),
			"error", err,
		)
		return
	}

	slog.Info(
		"received light event",
		"event", ev,
		"event_data", string(ev.RawData),
	)

	if ed.Action == "light_report_status" {
		lights := h.getAllLights()
		for _, l := range lights {
			l.ReportStatus()
		}
		return
	}

	var lights []*Light
	for _, target := range ed.Targets.Targets() {
		ts, err := h.resolveLight(target)
		if err != nil {
			slog.Warn(
				"Error resolving light target; ignoring",
				"target", target,
				"error", err,
			)
			continue
		}

		for _, t := range ts {
			l, ok := h.getLight(t)
			if !ok {
				slog.Info(
					"unknown light; ignoring",
					"light", t,
				)
				continue
			}

			slog.Info("event for light", "action", ed.Action, "target", t)
			lights = append(lights, l)
		}
	}

	for _, l := range lights {
		switch ed.Action {
		case "light_on":
			l.TurnOn()
		case "light_on_temporarily":
			var data LightOnTemporarilyEventData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.TurnOnTemporarily(data.Duration.ToDuration())
		case "light_fade_off":
			var data LightFadeOffEventData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.FadeOff(data.SlewDuration.ToDuration())
		case "light_off":
			l.TurnOff()
		case "light_brightness_up":
			var data LightBrightnessChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.BrightnessUp(data.Step)
		case "light_brightness_down":
			var data LightBrightnessChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.BrightnessDown(data.Step)
		case "light_color_up":
			var data LightColorChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.ColorUp(data.Step)
		case "light_color_down":
			var data LightColorChangeData
			if err := json.Unmarshal(ev.RawData, &data); err != nil {
				slog.Info(
					"error unmarshalling event data",
					"action", ed.Action,
					"event_data", string(ev.RawData),
					"error", err,
				)
			}
			l.ColorDown(data.Step)
		}
	}
}
