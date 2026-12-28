public struct StreamQuality: Codable, Equatable, Sendable {
  public enum Resolution: String, Codable, CaseIterable, Sendable {
    case automatic
    case uhd = "2160p"
    case qhd = "1440p"
    case fullHD = "1080p"
    case hd = "720p"

    var size: (width: Int, height: Int)? {
      switch self {
      case .automatic: nil
      case .uhd: (3840, 2160)
      case .qhd: (2560, 1440)
      case .fullHD: (1920, 1080)
      case .hd: (1280, 720)
      }
    }
  }

  public static let frameRates = [120, 60, 30]
  public static let bitrates = [50, 20, 10, 5, 2]

  public var resolution = Resolution.automatic
  public var framesPerSecond = 60
  public var megabits = 20

  public init() {}

  public var settings: StreamSettings {
    var settings = StreamSettings()
    if let size = resolution.size {
      (settings.maxWidth, settings.maxHeight, settings.keepsSize) = (size.width, size.height, true)
    }
    settings.maxFps = framesPerSecond
    settings.maxKbps = megabits * 1000
    return settings
  }
}
