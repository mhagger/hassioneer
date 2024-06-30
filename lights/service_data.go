package lights

// ServiceData is the data sent to a light when it is turned on, for
// example to adjust its brightness and color.
type ServiceData struct {
	Brightness int `json:"brightness,omitempty"`

	// ColorTemp is the color temperature in mireds
	// (micro-reciprocal-degrees-Kelvin).
	ColorTemp int `json:"color_temp,omitempty"`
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
