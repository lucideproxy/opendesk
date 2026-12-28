package layout

import "math"

type Scale float64

func (s Scale) Pixels(units float64) int { return int(math.Round(units * float64(s))) }

func (s Scale) Hairline() int { return max(1, s.Pixels(1)) }
