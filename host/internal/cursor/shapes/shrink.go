package shapes

func Shrink(source Bitmap, width, height int) (Bitmap, error) {
	target := NewBitmap(width, height)
	for y := range height {
		top, bottom := covered(y, height, source.Height)
		for x := range width {
			left, right := covered(x, width, source.Width)
			var sum [BytesPerPixel]int
			for row := top; row < bottom; row++ {
				for column := left; column < right; column++ {
					at := (row*source.Width + column) * BytesPerPixel
					for channel := range sum {
						sum[channel] += int(source.Data[at+channel])
					}
				}
			}
			count := (bottom - top) * (right - left)
			at := (y*width + x) * BytesPerPixel
			for channel := range sum {
				target.Data[at+channel] = byte((sum[channel] + count/2) / count)
			}
		}
	}
	return target, nil
}

func covered(index, targetSide, sourceSide int) (from, to int) {
	from = index * sourceSide / targetSide
	return from, max(from+1, (index+1)*sourceSide/targetSide)
}
