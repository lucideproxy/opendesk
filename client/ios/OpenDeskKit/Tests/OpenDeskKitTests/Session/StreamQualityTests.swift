import Testing

@testable import OpenDeskKit

struct StreamQualityTests {
  @Test func automaticLetsTheHostPickTheSize() {
    #expect(StreamQuality().settings == StreamSettings())
    #expect(!StreamQuality().settings.keepsSize)
  }

  @Test func aChosenSizeIsKept() {
    var quality = StreamQuality()
    quality.resolution = .fullHD
    quality.framesPerSecond = 30
    quality.megabits = 5
    let settings = quality.settings
    #expect(settings.maxWidth == 1920)
    #expect(settings.maxHeight == 1080)
    #expect(settings.keepsSize)
    #expect(settings.maxFps == 30)
    #expect(settings.maxKbps == 5000)
  }
}
