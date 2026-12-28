public enum RouteFailure: String, Error, Sendable {
  case timeout
  case connectionFailed
  case routeUnavailable
  case relayLimit
}

public struct TriedRoute: Equatable, Sendable {
  public let route: Route
  public let reason: RouteFailure

  public init(route: Route, reason: RouteFailure) {
    self.route = route
    self.reason = reason
  }
}

public enum SessionFailure: Error, Equatable, Sendable {
  case unsupportedCodec
  case grantFailed
  case serverUnreachable
  case serverError
  case rateLimited
  case hostOffline
  case hostUnknown
  case routesFailed([TriedRoute])
  case connectionLost
  case tampered
  case unauthorized
  case accessRemoved
  case busy
  case replaced
  case hostStopped
  case captureUnavailable
  case `internal`

  init(_ code: RejectCode) {
    switch code {
    case .unauthorized: self = .unauthorized
    case .busy: self = .busy
    case .captureUnavailable: self = .captureUnavailable
    case .unsupportedCodec: self = .unsupportedCodec
    case .internal: self = .internal
    }
  }
}

public enum CloseReason: Equatable, Sendable {
  case left
  case failed(SessionFailure)
}

public enum SessionState: Equatable, Sendable {
  case idle
  case connecting(Route?)
  case connected(Route, isRelayed: Bool, canControl: Bool)
  case reconnecting(Route?, retry: Int)
  case closed(CloseReason)

  public var isConnected: Bool {
    if case .connected = self { true } else { false }
  }

  public var isClosed: Bool {
    if case .closed = self { true } else { false }
  }
}
