//go:build windows

package windows

import (
	"log/slog"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/foundation"
)

const (
	bitsPerKilobit     = 1000
	bitsPerByte        = 8
	bufferedPerSecond  = 2
	longestGroup       = 30000
	commonLongestGroup = 3000
)

type codecSetting struct {
	name  string
	key   *windows.GUID
	value uint32
}

func configure(codec foundation.Codec, vendor uint32, settings pipeline.EncoderSettings) {
	apply(codec, codecSetting{"rate control", &foundation.SettingRateControl, foundation.RateControlConstant})
	if vendor == vendorIntel {
		apply(codec, codecSetting{"temporal layers", &foundation.SettingTemporalLayers, 1})
		applyIfPossible(codec, codecSetting{"scenario", &foundation.SettingScenario, foundation.ScenarioRemoteScreen})
	}
	if vendor == vendorQualcomm {
		apply(codec, codecSetting{"scenario", &foundation.SettingScenario, foundation.ScenarioCameraRecord})
	}
	logRefusal("bitrate", setBitrate(codec, settings.Kbps))
	if !apply(codec, codecSetting{"group length", &foundation.SettingGroupLength, longestGroup}) {
		apply(codec, codecSetting{"group length", &foundation.SettingGroupLength, commonLongestGroup})
	}
	apply(codec, codecSetting{"bidirectional pictures", &foundation.SettingBidirectional, 0})
	enable(codec, "low latency", &foundation.SettingLowLatency)
	if settings.Profile == media.ProfileHigh {
		enable(codec, "arithmetic coding", &foundation.SettingArithmeticCode)
	}
}

func setBitrate(codec foundation.Codec, kbps int) error {
	buffer := uint32(kbps * bitsPerKilobit / bitsPerByte / bufferedPerSecond)
	if err := codec.SetNumber(&foundation.SettingMeanBitrate, uint32(kbps*bitsPerKilobit)); err != nil {
		return err
	}
	apply(codec, codecSetting{"buffer size", &foundation.SettingBufferSize, buffer})
	return nil
}

func apply(codec foundation.Codec, setting codecSetting) bool {
	err := codec.SetNumber(setting.key, setting.value)
	logRefusal(setting.name, err)
	return err == nil
}

func applyIfPossible(codec foundation.Codec, setting codecSetting) {
	if codec.CanChange(setting.key) {
		apply(codec, setting)
	}
}

func enable(codec foundation.Codec, name string, key *windows.GUID) {
	if codec.CanChange(key) {
		logRefusal(name, codec.Enable(key))
	}
}

func logRefusal(name string, err error) {
	if err != nil {
		slog.Debug("the encoder keeps its own setting", "setting", name, "error", err)
	}
}
