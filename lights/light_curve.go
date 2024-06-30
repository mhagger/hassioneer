package lights

import (
	"log/slog"
	"time"
)

// LightCurve determines the brightness and color temperature to use
// for a light when adjusting is set to true.
type LightCurve interface {
	// GetServiceData returns the `ServiceData` that defines the
	// brightness and color temperature to use currently for a light.
	// If it returns brightness 0, then the light should be turned
	// off.
	GetServiceData(force bool) ServiceData
}

func (sd ServiceData) GetServiceData(_ bool) ServiceData {
	return sd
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
	elevationer Elevationer

	BrightnessCurve Curve
	ColorTempCurve  Curve
}

func DefaultLightCurve(elevationer Elevationer) *SimpleLightCurve {
	return &SimpleLightCurve{
		elevationer: elevationer,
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

func (lc *SimpleLightCurve) GetServiceData(_ bool) ServiceData {
	elevation := lc.elevationer.GetSolarElevation(time.Now())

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
