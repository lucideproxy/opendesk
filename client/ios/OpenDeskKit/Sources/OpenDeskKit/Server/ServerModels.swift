import Foundation

public struct ServerConfiguration: Codable, Equatable, Sendable {
  public let name: String
  public let routes: [Route]
  public let isSignupOpen: Bool
  public let sendsEmail: Bool

  private enum CodingKeys: String, CodingKey {
    case name, routes
    case isSignupOpen = "signup"
    case sendsEmail = "email"
  }
}

public struct Login: Codable, Equatable, Sendable {
  public let sessionId: String
  public let userId: String
  public let email: String
}

public struct Machine: Codable, Hashable, Identifiable, Sendable {
  public let id: Identifier
  public let name: String
  public let platform: Platform
  public let hostKey: PublicKey
  public let isOnline: Bool
  public let lastSeenAt: Date?

  private enum CodingKeys: String, CodingKey {
    case id, name, platform, hostKey, lastSeenAt
    case isOnline = "online"
  }
}

public struct SignedInDevice: Codable, Equatable, Identifiable, Sendable {
  public let key: PublicKey
  public let label: String
  public let createdAt: Date

  public var id: PublicKey { key }
}

public struct MachineName: Equatable, Sendable {
  public static let longest = 64

  public let text: String

  public init?(_ typed: String) {
    let trimmed = typed.trimmingCharacters(in: .whitespacesAndNewlines)
    guard (1...Self.longest).contains(trimmed.utf16.count),
      trimmed.unicodeScalars.allSatisfy({ $0.properties.generalCategory != .control })
    else { return nil }
    text = trimmed
  }
}
