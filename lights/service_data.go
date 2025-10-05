package lights

import "math"

// ServiceData is the data sent to a light when it is turned on, for
// example to adjust its brightness and color. Brightness == 0 implies
// that the light should be turned off.
type ServiceData struct {
	Brightness int `json:"brightness,omitempty"`

	// ColorTemp is the color temperature in mireds
	// (micro-reciprocal-degrees-Kelvin).
	ColorTemp int `json:"color_temp,omitempty"`
}

// NewServiceData returns a `ServiceData` object representing the
// given brightness (between 0 and 1) and color temperature in Kelvin.
func NewServiceData(brightness float64, colorTempKelvin float64) ServiceData {
	if brightness <= 0 {
		return ServiceData{}
	}
	brightness = clamp(0, brightness, 1)
	colorTempKelvin = clamp(2202, colorTempKelvin, 4000)
	return ServiceData{
		Brightness: int(math.Round(255 * brightness)),
		ColorTemp:  int(math.Round(KelvinToMireds(colorTempKelvin))),
	}
}

func (sd ServiceData) On() bool {
	return sd.Brightness != 0
}

// GetServiceData makes `ServiceData` implement `LightCurve` (i.e., by
// always returning itself).
func (sd ServiceData) GetServiceData(_ bool) ServiceData {
	return sd
}

var DefaultServiceData = NewServiceData(1, 4000)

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

func clamp(lo, x, hi float64) float64 {
	if x <= lo {
		return lo
	}
	if x >= hi {
		return hi
	}
	return x
}
