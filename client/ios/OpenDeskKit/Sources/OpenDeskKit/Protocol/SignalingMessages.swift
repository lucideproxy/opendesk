import Foundation

public struct ServerReady: Equatable, Sendable, Codable {
  public let role: String
  public let machineId: Identifier
  public let hostOnline: Bool
  public let routes: [Route]
  public let routeTimeoutMs: Int
}

public struct ServerPresence: Equatable, Sendable, Codable {
  public let hostOnline: Bool
}

public struct ServerProblem: Equatable, Sendable, Codable {
  public let code: ServerProblemCode
  public let message: String
  public let sessionId: Identifier?
  public let attempt: Int?
}

public struct IceServer: Equatable, Sendable, Codable {
  public let urls: [String]
  public let username: String?
  public let credential: String?

  public init(urls: [String], username: String? = nil, credential: String? = nil) {
    self.urls = urls
    self.username = username
    self.credential = credential
  }
}

public struct SessionICE: Equatable, Sendable, Codable {
  public let sessionId: Identifier
  public let attempt: Int
  public let route: Route
  public let relayOnly: Bool
  public let iceServers: [IceServer]
}

public struct SessionOffer: Equatable, Sendable, Codable {
  public let sessionId: Identifier
  public let attempt: Int
  public let sdp: String
  public let challenge: Challenge
  public let signature: Signature
}

public struct SessionAnswer: Equatable, Sendable, Codable {
  public let sessionId: Identifier
  public let attempt: Int
  public let sdp: String
  public let signature: Signature
}

public struct IceCandidate: Equatable, Sendable, Codable {
  public let candidate: String
  public let sdpMid: String?
  public let sdpMLineIndex: Int?
  public let usernameFragment: String?

  public init(
    candidate: String, sdpMid: String?, sdpMLineIndex: Int?, usernameFragment: String? = nil
  ) {
    self.candidate = candidate
    self.sdpMid = sdpMid
    self.sdpMLineIndex = sdpMLineIndex
    self.usernameFragment = usernameFragment
  }
}

public struct SessionCandidate: Equatable, Sendable {
  public let sessionId: Identifier
  public let attempt: Int
  public let candidate: IceCandidate?

  public init(sessionId: Identifier, attempt: Int, candidate: IceCandidate?) {
    self.sessionId = sessionId
    self.attempt = attempt
    self.candidate = candidate
  }
}

extension SessionCandidate: Codable {
  private enum Key: CodingKey {
    case sessionId, attempt, candidate
  }

  public init(from decoder: any Decoder) throws {
    let container = try decoder.container(keyedBy: Key.self)
    sessionId = try container.decode(Identifier.self, forKey: .sessionId)
    attempt = try container.decode(Int.self, forKey: .attempt)
    candidate = try container.decode(IceCandidate?.self, forKey: .candidate)
  }

  public func encode(to encoder: any Encoder) throws {
    var container = encoder.container(keyedBy: Key.self)
    try container.encode(sessionId, forKey: .sessionId)
    try container.encode(attempt, forKey: .attempt)
    try container.encode(candidate, forKey: .candidate)
  }
}

public struct SessionReject: Equatable, Sendable, Codable {
  public let sessionId: Identifier
  public let attempt: Int
  public let code: RejectCode
}

public struct SessionEnd: Equatable, Sendable, Codable {
  public let sessionId: Identifier
  public let attempt: Int
  public let code: EndCode
}

public struct VideoRequest: Equatable, Sendable, Codable {
  public let codecs: [VideoCodec]
  public let maxWidth: Int
  public let maxHeight: Int
  public let maxFps: Int
  public let cursor: String?
}

public struct SessionRequest: Equatable, Sendable, Codable {
  public let sessionId: Identifier
  public let attempt: Int
  public let route: Route
  public let grant: String
  public let challenge: Challenge
  public let video: VideoRequest
}
