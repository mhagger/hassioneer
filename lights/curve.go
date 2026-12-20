package lights

type Curve interface {
	Evaluate(x float64) float64
}

type Point struct {
	X, Y float64
}

type Constant struct {
	Y float64
}

func (c Constant) Evaluate(x float64) float64 {
	return c.Y
}

type Line struct {
	p0 Point
	p1 Point
}

func NewLine(p0, p1 Point) Curve {
	// Avoid divide by zero. This comparison is written to handle NaN
	// values correctly.
	if !(p0.X != p1.X) {
		return Constant{0.5 * (p0.Y + p1.Y)}
	}

	if p0.X > p1.X {
		p0, p1 = p1, p0
	}
	return Line{
		p0: p0,
		p1: p1,
	}
}

func (l Line) Evaluate(x float64) float64 {
	return (l.p0.Y*(l.p1.X-x) + l.p1.Y*(x-l.p0.X)) / (l.p1.X - l.p0.X)
}
