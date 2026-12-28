import CoreVideo
import Foundation
import OpenDeskKit
@preconcurrency import WebRTC

public struct VideoPicture: @unchecked Sendable {
  public let pixels: CVPixelBuffer

  public init(pixels: CVPixelBuffer) {
    self.pixels = pixels
  }
}

public protocol PictureSink: AnyObject, Sendable {
  func show(_ picture: VideoPicture)
}

@MainActor
public final class WebRTCEngine {
  public static let shared = WebRTCEngine()

  private let factory: RTCPeerConnectionFactory

  private init() {
    Self.leaveSoundAlone()
    factory = RTCPeerConnectionFactory(
      encoderFactory: RTCVideoEncoderFactoryH264(), decoderFactory: RTCVideoDecoderFactoryH264())
  }

  public var codecs: [VideoCodec] {
    let supported = factory.rtpReceiverCapabilities(forKind: kRTCMediaStreamTrackKindVideo).codecs
      .compactMap { H264Profile.codec(name: $0.name, parameters: $0.parameters) }
    return VideoCodec.allCases.filter(supported.contains)
  }

  public func makePeer(_ configuration: PeerConfiguration, showing sink: any PictureSink)
    -> any PeerTransport
  {
    WebRTCPeer(configuration, factory: factory, sink: sink)
  }

  private static func leaveSoundAlone() {
    #if os(iOS)
      let sound = RTCAudioSession.sharedInstance()
      sound.useManualAudio = true
      sound.isAudioEnabled = false
    #endif
  }
}

enum H264Profile {
  private static let high = 0x64
  private static let baseline = 0x42
  private static let constrained = 0x40

  static func codec(name: String, parameters: [String: String]) -> VideoCodec? {
    guard name.uppercased() == "H264", parameters["packetization-mode"] == "1",
      let level = parameters["profile-level-id"], level.count == 6,
      let value = Int(level, radix: 16)
    else { return nil }
    let (profile, constraints) = (value >> 16, value >> 8 & 0xFF)
    if profile == high { return .h264High }
    return profile == baseline && constraints & constrained != 0 ? .h264Baseline : nil
  }
}
