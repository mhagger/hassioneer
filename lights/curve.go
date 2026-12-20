package lights

type Curve interface {
	Evaluate(x float64) float64
}

type Point struct {
	X, Y float64
}

type Line struct {
	p0 Point
	p1 Point
}

func NewLine(p0, p1 Point) Line {
	if p0.X > p1.X {
		p0, p1 = p1, p0
	}
	return Line{
		p0: p0,
		p1: p1,
	}
}

func (l Line) Evaluate(x float64) float64 {
	switch {
	case x < l.p0.X:
		return l.p0.Y
	case x > l.p1.X:
		return l.p1.Y
	case l.p1.X == l.p0.X:
		// Avoid division by zero.
		return l.p0.Y
	default:
		return (l.p0.Y*(l.p1.X-x) + l.p1.Y*(x-l.p0.X)) / (l.p1.X - l.p0.X)
	}
}
