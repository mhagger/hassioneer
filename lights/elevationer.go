package lights

import (
	"time"

	"github.com/nathan-osman/go-sunrise"
)

type Elevationer interface {
	// GetSolarElevation returns the solar elevation at time `t`.
	GetSolarElevation(t time.Time) float64
}

// Location is an `Elevationer` that determines the elevation
// from the longitude and latitude configured for the app.
type Location struct {
	latitude, longitude float64
}

func NewLocation(latitude, longitude float64) Location {
	return Location{
		latitude:  latitude,
		longitude: longitude,
	}
}

func (loc Location) GetSolarElevation(t time.Time) float64 {
	return sunrise.Elevation(
		loc.latitude, loc.longitude, t,
	)
}
