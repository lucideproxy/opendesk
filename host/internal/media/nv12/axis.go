package nv12

const (
	weightBits = 8
	fullWeight = 1 << weightBits
)

type axis struct {
	length  int
	scaled  bool
	taps    int
	starts  []int
	weights []uint64
}

func newAxis(from, to int) axis {
	if from == to || from == to+1 {
		return axis{length: to}
	}
	made := axis{length: to, scaled: true, starts: make([]int, to)}
	for index := range to {
		made.taps = max(made.taps, end(index, from, to)-index*from/to)
	}
	made.weights = make([]uint64, to*made.taps)
	for index := range to {
		made.starts[index] = min(index*from/to, from-made.taps)
		made.spread(index, from)
	}
	return made
}

func end(index, from, to int) int { return ((index+1)*from + to - 1) / to }

func (a axis) spread(index, from int) {
	begin, finish := index*from, (index+1)*from
	covered := 0
	for tap := range a.taps {
		upTo := min(finish, (a.starts[index]+tap+1)*a.length)
		reached := (max(0, upTo-begin)*fullWeight + from/2) / from
		a.weights[index*a.taps+tap] = uint64(reached - covered)
		covered = reached
	}
}

func (a axis) at(index int) (start int, weights []uint64) {
	return a.starts[index], a.weights[index*a.taps:][:a.taps]
}
