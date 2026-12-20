package lights_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mhagger/hassioneer/lights"
)

func TestLine(t *testing.T) {
	p0 := lights.Point{10, 20}
	p1 := lights.Point{30, 130}
	line := lights.NewLine(p0, p1)

	delta := 0.0001

	// Endpoints:
	assert.InDelta(t, 20.0, line.Evaluate(10), delta)
	assert.InDelta(t, 130.0, line.Evaluate(30), delta)

	// Midpoint:
	assert.InDelta(t, 75.0, line.Evaluate(20), delta)

	// Out of range:
	assert.InDelta(t, -90, line.Evaluate(-10), delta)
	assert.InDelta(t, 240, line.Evaluate(50), delta)
}
