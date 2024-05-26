package lights

import (
	"log/slog"
	"time"

	"github.com/nathan-osman/go-sunrise"
	gaapp "saml.dev/gome-assistant/app"
)

type LightCurve interface {
	GetServiceData() ServiceData
}

// ServiceData is the data sent to a light when it is turned on, for
// example to adjust its brightness and color.
type ServiceData struct {
	Brightness int `json:"brightness,omitempty"`

	// ColorTemp is the color temperature in mireds.
	ColorTemp int `json:"color_temp,omitempty"`
}

type Curve interface {
	Evaluate(x float64) float64
}

type Line struct {
	XMin, YMin float64
	XMax, YMax float64
}

func (l Line) Evaluate(x float64) float64 {
	switch {
	case x < l.XMin:
		return l.YMin
	case x > l.XMax:
		return l.YMax
	case l.XMax == l.XMin:
		// Avoid division by zero.
		return l.YMin
	default:
		return l.YMin + (l.YMax-l.YMin)*(x-l.XMin)/(l.XMax-l.XMin)
	}
}

type SimpleLightCurve struct {
	app *gaapp.App

	BrightnessCurve Curve
	ColorTempCurve  Curve
}

func DefaultLightCurve(app *gaapp.App) *SimpleLightCurve {
	return &SimpleLightCurve{
		app: app,
		BrightnessCurve: Line{
			XMin: -10, YMin: 0.2 * 255,
			XMax: +10, YMax: 1.0 * 255,
		},
		ColorTempCurve: Line{
			XMin: -10, YMin: KelvinToMireds(2202),
			XMax: +10, YMax: KelvinToMireds(4000),
		},
	}
}

func MiredsToKelvin(mireds float64) float64 {
	if !(mireds > 0) {
		// This is the minimum, at least for some lights:
		mireds = 250
	}
	return 1_000_000 / mireds
}

func KelvinToMireds(temp float64) float64 {
	if !(temp > 0) {
		// This is the maximum, at least for some lights:
		return 464
	}
	return 1_000_000 / temp
}

func (lc *SimpleLightCurve) GetServiceData() ServiceData {
	elevation := sunrise.Elevation(
		lc.app.State.Latitude(), lc.app.State.Longitude(), time.Now(),
	)

	serviceData := ServiceData{
		Brightness: int(lc.BrightnessCurve.Evaluate(elevation)),
		ColorTemp:  int(lc.ColorTempCurve.Evaluate(elevation)),
	}

	slog.Debug(
		"current elevation",
		"elevation", elevation,
		"service_data", serviceData,
		"kelvin", MiredsToKelvin(float64(serviceData.ColorTemp)),
	)

	return serviceData
}
