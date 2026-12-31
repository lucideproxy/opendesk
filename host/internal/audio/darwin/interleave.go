//go:build darwin

package darwin

func interleave(left, right []float32, stride int) []float32 {
	samples := make([]float32, 0, 2*(len(left)/stride+1))
	for index := 0; index < len(left); index += stride {
		samples = append(samples, left[index], right[index])
	}
	return samples
}
