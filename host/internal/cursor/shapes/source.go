package shapes

type Area struct {
	X, Y          float64
	Width, Height float64
	PointWidth    float64
}

type Source struct {
	Display  func() (Area, error)
	Location func() (Point, error)
	Visible  func() bool
	Look     func(*Look) error
	Scale    Scaler
}

func (a Area) contains(p Point) bool {
	return p.X >= a.X && p.X < a.X+a.Width && p.Y >= a.Y && p.Y < a.Y+a.Height
}

func (a Area) normalize(p Point) (x, y float64) {
	return min(max((p.X-a.X)/a.Width, 0), 1), min(max((p.Y-a.Y)/a.Height, 0), 1)
}
