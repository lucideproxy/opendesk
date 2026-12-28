import Foundation

public struct SessionTiming: Sendable {
  public var readyTimeout: TimeInterval = 10
  public var pingInterval: TimeInterval = 10
  public var disconnectGrace: TimeInterval = 3
  public var endReasonGrace: TimeInterval = 0.5
  public var statsInterval: TimeInterval = 1
  public var stableAfter: TimeInterval = 10
  public var viewportSettle: TimeInterval = 0.5
  public var retryDelays: [TimeInterval] = [0.5, 0.5, 1, 2, 4, 8, 15, 15, 15, 15]

  public init() {}

  private static let jitter = 0.2

  func retryDelay(_ retry: Int, random: Double) -> TimeInterval? {
    guard retryDelays.indices.contains(retry) else { return nil }
    if retry == 0 { return retryDelays[0] * random }
    return retryDelays[retry] * (1 - Self.jitter + random * 2 * Self.jitter)
  }
}

extension SessionFailure {
  var isFinal: Bool {
    switch self {
    case .tampered, .unauthorized, .accessRemoved, .busy, .unsupportedCodec, .replaced,
      .hostStopped:
      true
    case .grantFailed, .serverUnreachable, .serverError, .rateLimited, .hostUnknown, .hostOffline,
      .routesFailed, .connectionLost, .captureUnavailable, .internal:
      false
    }
  }

  var endCode: EndCode {
    switch self {
    case .tampered: .tampered
    case .routesFailed, .connectionLost: .routeFailed
    default: .viewerLeft
    }
  }

  public var mayBeSignedOut: Bool {
    switch self {
    case .accessRemoved, .serverUnreachable, .unauthorized: true
    default: false
    }
  }
}
