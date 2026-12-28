import Foundation

public protocol CheckedText: Codable, Hashable, Sendable, CustomStringConvertible {
  var text: String { get }
  init?(_ text: String)
}

extension CheckedText {
  public var description: String { text }

  public init(from decoder: any Decoder) throws {
    let container = try decoder.singleValueContainer()
    let text = try container.decode(String.self)
    guard let checked = Self(text) else {
      throw DecodingError.dataCorruptedError(
        in: container, debugDescription: "not a valid \(Self.self)")
    }
    self = checked
  }

  public func encode(to encoder: any Encoder) throws {
    var container = encoder.singleValueContainer()
    try container.encode(text)
  }
}

public enum Base64URL {
  static func contains(_ byte: UInt8) -> Bool {
    switch byte {
    case UInt8(ascii: "a")...UInt8(ascii: "z"), UInt8(ascii: "A")...UInt8(ascii: "Z"),
      UInt8(ascii: "0")...UInt8(ascii: "9"), UInt8(ascii: "-"), UInt8(ascii: "_"):
      true
    default:
      false
    }
  }

  public static func encode(_ data: some DataProtocol) -> String {
    Data(data).base64EncodedString()
      .replacingOccurrences(of: "+", with: "-")
      .replacingOccurrences(of: "/", with: "_")
      .replacingOccurrences(of: "=", with: "")
  }

  public static func decode(_ text: String) -> Data? {
    guard text.utf8.allSatisfy(contains) else { return nil }
    let standard =
      text
      .replacingOccurrences(of: "-", with: "+")
      .replacingOccurrences(of: "_", with: "/")
    let padding = String(repeating: "=", count: (4 - standard.count % 4) % 4)
    guard let data = Data(base64Encoded: standard + padding), encode(data) == text else {
      return nil
    }
    return data
  }
}

public struct Identifier: CheckedText {
  public let text: String

  public init?(_ text: String) {
    guard (16...64).contains(text.utf8.count), text.utf8.allSatisfy(Base64URL.contains) else {
      return nil
    }
    self.text = text
  }

  private init(randomBytes: Data) {
    text = Base64URL.encode(randomBytes)
  }

  public static func random() -> Identifier {
    Identifier(randomBytes: Data.random(count: 16))
  }
}

public struct PublicKey: CheckedText {
  public let bytes: Data

  public var text: String { Base64URL.encode(bytes) }

  public init?(_ text: String) {
    guard let bytes = Base64URL.decode(text), bytes.count == 32 else { return nil }
    self.bytes = bytes
  }

  init(bytes: Data) {
    self.bytes = bytes
  }
}

public struct Challenge: CheckedText {
  public let bytes: Data

  public var text: String { Base64URL.encode(bytes) }

  public init?(_ text: String) {
    guard let bytes = Base64URL.decode(text), bytes.count == 32 else { return nil }
    self.bytes = bytes
  }

  private init(bytes: Data) {
    self.bytes = bytes
  }

  public static func random() -> Challenge {
    Challenge(bytes: Data.random(count: 32))
  }
}

public struct Proof: CheckedText {
  public let bytes: Data

  public var text: String { Base64URL.encode(bytes) }

  public init?(_ text: String) {
    guard let bytes = Base64URL.decode(text), bytes.count == 32 else { return nil }
    self.bytes = bytes
  }

  init(bytes: Data) {
    self.bytes = bytes
  }
}

public struct Signature: CheckedText {
  public let bytes: Data

  public var text: String { Base64URL.encode(bytes) }

  public init?(_ text: String) {
    guard let bytes = Base64URL.decode(text), bytes.count == 64 else { return nil }
    self.bytes = bytes
  }

  init(bytes: Data) {
    self.bytes = bytes
  }
}

extension Data {
  static func random(count: Int) -> Data {
    var generator = SystemRandomNumberGenerator()
    return Data((0..<count).map { _ in UInt8.random(in: .min ... .max, using: &generator) })
  }
}
