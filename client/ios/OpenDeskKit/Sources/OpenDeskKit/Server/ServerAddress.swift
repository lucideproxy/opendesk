import Foundation

public struct ServerAddress: Hashable, Sendable, Codable {
  public enum Problem: Error, Equatable, Sendable {
    case notAnAddress
    case insecure
  }

  public let origin: String

  public init(typed: String) throws(Problem) {
    let trimmed = typed.trimmingCharacters(in: .whitespacesAndNewlines)
    let text = trimmed.contains("://") ? trimmed : "https://\(trimmed)"
    guard let parts = URLComponents(string: text), let scheme = parts.scheme?.lowercased(),
      let host = parts.encodedHost?.lowercased(), !host.isEmpty, parts.user == nil,
      parts.password == nil, parts.query == nil, parts.fragment == nil,
      parts.path.allSatisfy({ $0 == "/" }),
      let defaultPort = ["https": 443, "http": 80][scheme]
    else { throw .notAnAddress }
    guard scheme == "https" || Self.isLoopback(host) else { throw .insecure }
    let port = parts.port.map { $0 == defaultPort ? "" : ":\($0)" } ?? ""
    origin = "\(scheme)://\(host)\(port)"
  }

  public init(from decoder: any Decoder) throws {
    try self.init(typed: try decoder.singleValueContainer().decode(String.self))
  }

  public func encode(to encoder: any Encoder) throws {
    var container = encoder.singleValueContainer()
    try container.encode(origin)
  }

  public var name: String {
    origin.split(separator: "/").last.map(String.init) ?? origin
  }

  public func url(_ path: String) -> URL {
    URL(string: "\(origin)\(path)")!
  }

  public func signalingURL(for machineId: Identifier) -> URL {
    let socketOrigin = "ws" + origin.dropFirst("http".count)
    return URL(string: "\(socketOrigin)/api/signal/\(machineId.text)?role=viewer")!
  }

  private static func isLoopback(_ host: String) -> Bool {
    let bare = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
    if bare == "localhost" || bare == "::1" { return true }
    let parts = bare.split(separator: ".", omittingEmptySubsequences: false)
    return parts.count == 4 && parts.first == "127" && parts.allSatisfy { UInt8($0) != nil }
  }
}
