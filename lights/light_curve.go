package lights

import (
	"log/slog"
	"math"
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

type InterpolatedLightCurve struct {
	elevationer Elevationer

	manual              bool
	interpolationPoints []InterpolationPoint
}

type InterpolationPoint struct {
	Elevation   float64
	ServiceData ServiceData
}

func NewInterpolatedLightCurve(
	elevationer Elevationer, interpolationPoints []InterpolationPoint, manual bool,
) LightCurve {
	if len(interpolationPoints) == 0 {
		return DefaultServiceData
	}

	ilc := InterpolatedLightCurve{
		elevationer:         elevationer,
		manual:              manual,
		interpolationPoints: make([]InterpolationPoint, 0, len(interpolationPoints)),
	}

	// FIXME: add sanity checks, for example that the elevations are
	// in ascending order.
	ilc.interpolationPoints = append(ilc.interpolationPoints, interpolationPoints...)

	return ilc
}

func (ilc InterpolatedLightCurve) GetServiceData(force bool) ServiceData {
	elevation := ilc.elevationer.GetSolarElevation(time.Now())

	if p := ilc.interpolationPoints[0]; elevation <= p.Elevation {
		sd := p.ServiceData

		slog.Debug(
			"computed service data",
			"case", "nighttime",
			"daytime", "auto",
			"elevation", elevation,
			"service_data", sd,
			"kelvin", MiredsToKelvin(float64(sd.ColorTemp)),
		)

		return sd
	}

	if p := ilc.interpolationPoints[len(ilc.interpolationPoints)-1]; elevation >= p.Elevation {
		if ilc.manual && !force {
			slog.Debug(
				"computed service data",
				"case", "daytime",
				"daytime", "manual",
				"elevation", elevation,
				"service_data", "OFF",
			)

			return ServiceData{}
		}

		sd := p.ServiceData

		slog.Debug(
			"computed service data",
			"case", "daytime",
			"daytime", "auto",
			"elevation", elevation,
			"service_data", sd,
			"kelvin", MiredsToKelvin(float64(sd.ColorTemp)),
		)

		return sd
	}

	for i := 1; i < len(ilc.interpolationPoints); i++ {
		p0, p1 := ilc.interpolationPoints[i-1], ilc.interpolationPoints[i]
		if p0.Elevation <= elevation && elevation <= p1.Elevation {
			brightnessCurve := Line{
				XMin: p0.Elevation, YMin: float64(p0.ServiceData.Brightness),
				XMax: p1.Elevation, YMax: float64(p1.ServiceData.Brightness),
			}
			colorTempCurve := Line{
				XMin: p0.Elevation, YMin: float64(p0.ServiceData.ColorTemp),
				XMax: p1.Elevation, YMax: float64(p1.ServiceData.ColorTemp),
			}

			sd := ServiceData{
				Brightness: int(math.Round(brightnessCurve.Evaluate(elevation))),
				ColorTemp:  int(math.Round(colorTempCurve.Evaluate(elevation))),
			}

			slog.Debug(
				"computed service data",
				"case", "interpolating",
				"elevation", elevation,
				"index", i,
				"service_data", sd,
				"kelvin", MiredsToKelvin(float64(sd.ColorTemp)),
			)

			return sd
		}
	}

	// This shouldn't happen.
	slog.Error("internal error: no handling for elevation", "elevation", elevation)
	return ServiceData{}
}
