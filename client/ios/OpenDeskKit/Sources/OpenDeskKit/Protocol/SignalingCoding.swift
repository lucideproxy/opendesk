import Foundation

public enum ServerMessage: Equatable, Sendable {
  case ready(ServerReady)
  case presence(ServerPresence)
  case problem(ServerProblem)
  case ice(SessionICE)
  case offer(SessionOffer)
  case candidate(SessionCandidate)
  case reject(SessionReject)
  case end(SessionEnd)

  public init(text: String) throws {
    let data = try MessageCoding.checkedData(text)
    switch try MessageCoding.type(of: data) {
    case "server.ready": self = .ready(try MessageCoding.decode(data))
    case "server.presence": self = .presence(try MessageCoding.decode(data))
    case "server.error": self = .problem(try MessageCoding.decode(data))
    case "session.ice": self = .ice(try MessageCoding.decode(data))
    case "session.offer": self = .offer(try MessageCoding.decode(data))
    case "session.candidate": self = .candidate(try MessageCoding.decode(data))
    case "session.reject": self = .reject(try MessageCoding.decode(data))
    case "session.end": self = .end(try MessageCoding.decode(data))
    case let other: throw InvalidMessage("unknown type \(other)")
    }
    try validate()
  }

  private func validate() throws {
    switch self {
    case .ready(let ready):
      try require(ready.role == "viewer", "role")
      try require((500...60_000).contains(ready.routeTimeoutMs), "routeTimeoutMs")
    case .presence:
      break
    case .problem(let problem):
      try require(problem.message.utf16.count <= 512, "message")
      if let attempt = problem.attempt { try requireAttempt(attempt) }
    case .ice(let ice):
      try requireAttempt(ice.attempt)
      try requireServers(ice.iceServers)
    case .offer(let offer):
      try requireAttempt(offer.attempt)
      try require((1...65_536).contains(offer.sdp.utf16.count), "sdp")
    case .candidate(let shared):
      try requireAttempt(shared.attempt)
      try require((shared.candidate?.candidate.utf16.count ?? 0) <= 2048, "candidate")
    case .reject(let reject):
      try requireAttempt(reject.attempt)
    case .end(let end):
      try requireAttempt(end.attempt)
    }
  }
}

public enum ViewerMessage: Equatable, Sendable {
  case request(SessionRequest)
  case answer(SessionAnswer)
  case candidate(SessionCandidate)
  case end(SessionEnd)

  public func encoded() throws -> String {
    switch self {
    case .request(let request): try MessageCoding.encode("session.request", request)
    case .answer(let answer): try MessageCoding.encode("session.answer", answer)
    case .candidate(let candidate): try MessageCoding.encode("session.candidate", candidate)
    case .end(let end): try MessageCoding.encode("session.end", end)
    }
  }
}

public struct InvalidMessage: Error, Equatable, Sendable {
  public let reason: String

  init(_ reason: String) {
    self.reason = reason
  }
}

enum MessageCoding {
  static let maxBytes = 131_072

  private struct Envelope: Decodable {
    let type: String
  }

  private struct Outgoing<Payload: Encodable>: Encodable {
    enum Key: CodingKey {
      case type
    }

    let type: String
    let payload: Payload

    func encode(to encoder: any Encoder) throws {
      var container = encoder.container(keyedBy: Key.self)
      try container.encode(type, forKey: .type)
      try payload.encode(to: encoder)
    }
  }

  static func checkedData(_ text: String) throws -> Data {
    let data = Data(text.utf8)
    try require(data.count <= maxBytes, "size")
    return data
  }

  static func type(of data: Data) throws -> String {
    try decode(data, as: Envelope.self).type
  }

  static func decode<Payload: Decodable>(_ data: Data, as payload: Payload.Type = Payload.self)
    throws -> Payload
  {
    try JSONDecoder().decode(payload, from: data)
  }

  static func encode(_ type: String, _ payload: some Encodable) throws -> String {
    let encoder = JSONEncoder()
    encoder.outputFormatting = .withoutEscapingSlashes
    return String(
      decoding: try encoder.encode(Outgoing(type: type, payload: payload)), as: UTF8.self)
  }
}

func require(_ isValid: Bool, _ field: String) throws {
  if !isValid { throw InvalidMessage("\(field) is out of range") }
}

private func requireAttempt(_ attempt: Int) throws {
  try require((1...1_000_000).contains(attempt), "attempt")
}

private func requireServers(_ servers: [IceServer]) throws {
  let limit = 16
  let schemes = ["stun:", "stuns:", "turn:", "turns:"]
  let urls = servers.flatMap(\.urls)
  try require(servers.count <= limit && urls.count <= limit, "iceServers")
  try require(urls.allSatisfy { url in schemes.contains { url.hasPrefix($0) } }, "iceServers")
}
