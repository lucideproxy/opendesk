public enum Route: String, Codable, Sendable, CaseIterable {
  case direct, cloudflare, coturn

  public var isRelay: Bool { self != .direct }
}

public enum VideoCodec: String, Codable, Sendable, CaseIterable {
  case h264High = "h264-high"
  case h264Baseline = "h264-baseline"
}

public enum RejectCode: String, Codable, Sendable {
  case unauthorized, busy
  case captureUnavailable = "capture-unavailable"
  case unsupportedCodec = "unsupported-codec"
  case `internal`
}

public enum EndCode: String, Codable, Sendable {
  case viewerLeft = "viewer-left"
  case hostStopped = "host-stopped"
  case replaced
  case hostDisconnected = "host-disconnected"
  case accessRemoved = "access-removed"
  case routeFailed = "route-failed"
  case tampered
  case `internal`
}

public enum ServerProblemCode: String, Codable, Sendable {
  case badMessage = "bad-message"
  case hostOffline = "host-offline"
  case routeUnavailable = "route-unavailable"
  case relayLimit = "relay-limit"
  case rateLimited = "rate-limited"
  case `internal`
}

public enum NoticeCode: String, Codable, Sendable {
  case screenPermissionMissing = "screen-permission-missing"
  case inputPermissionMissing = "input-permission-missing"
  case displayChanged = "display-changed"
}

public enum Platform: String, Codable, Sendable {
  case macos, windows, linux
}
