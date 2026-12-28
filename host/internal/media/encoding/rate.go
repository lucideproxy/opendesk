package encoding

import "github.com/lucideproxy/opendesk/host/internal/media/pipeline"

const (
	mostBitsPerPixel = 3
	bitsPerKilobit   = 1000
	farPercent       = 25
)

func affordable(settings pipeline.EncoderSettings) pipeline.EncoderSettings {
	settings.FPS = pipeline.AllowedFrameRate(settings.Size, settings.FPS)
	pixelsPerSecond := settings.Size.Width * settings.Size.Height * settings.FPS
	settings.Kbps = max(1, min(settings.Kbps, pixelsPerSecond*mostBitsPerPixel/bitsPerKilobit))
	return settings
}

func isFarFrom(current, wanted int) bool {
	return max(current-wanted, wanted-current)*100 > current*farPercent
}
