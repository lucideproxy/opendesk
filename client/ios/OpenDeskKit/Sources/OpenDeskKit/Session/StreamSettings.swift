public struct StreamSettings: Equatable, Sendable {
  public var maxWidth = 3840
  public var maxHeight = 2160
  public var maxFps = 60
  public var maxKbps = 20_000
  public var keepsSize = false

  public init() {}

  func videoRequest(codecs: [VideoCodec]) -> VideoRequest {
    VideoRequest(
      codecs: codecs, maxWidth: maxWidth, maxHeight: maxHeight, maxFps: maxFps, cursor: "local")
  }

  var message: ControlToHost {
    .settings(
      maxKbps: maxKbps, maxFps: maxFps,
      size: PictureLimit(maxWidth: maxWidth, maxHeight: maxHeight, keep: keepsSize))
  }
}
