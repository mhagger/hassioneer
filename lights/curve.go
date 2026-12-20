package lights

type Curve interface {
	Evaluate(x float64) float64
}

type Line struct {
	XMin, YMin float64
	XMax, YMax float64
}

func NewLine(xMin, yMin, xMax, yMax float64) Line {
	return Line{
		XMin: xMin,
		YMin: yMin,
		XMax: xMax,
		YMax: yMax,
	}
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
