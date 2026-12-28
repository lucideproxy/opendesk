import Foundation

enum Crockford {
  static let alphabet = Array("0123456789ABCDEFGHJKMNPQRSTVWXYZ")

  static func normalized(_ text: String) -> String {
    let kept = text.uppercased().filter { !$0.isWhitespace && $0 != "-" }
    return String(
      kept.map { character in
        switch character {
        case "O": "0"
        case "I", "L": "1"
        default: character
        }
      })
  }

  static func grouped(_ text: String, by size: Int) -> String {
    let characters = Array(text)
    return stride(from: 0, to: characters.count, by: size)
      .map { String(characters[$0..<min($0 + size, characters.count)]) }
      .joined(separator: "-")
  }
}

public struct PairingCode: Equatable, Sendable {
  public static let length = 20
  public static let groupLength = 5

  public let lookup: String
  public let secret: String

  public init?(typed: String) {
    let code = Crockford.normalized(typed)
    guard code.count == Self.length, code.allSatisfy(Crockford.alphabet.contains) else {
      return nil
    }
    lookup = String(code.prefix(Self.groupLength))
    secret = String(code.dropFirst(Self.groupLength))
  }

  public var printed: String { Crockford.grouped(lookup + secret, by: Self.groupLength) }
}

public struct PairingCodeEntry: Equatable, Sendable {
  public enum Problem: Equatable, Sendable {
    case empty
    case containsU
    case missing(Int)
    case tooLong(Int)
  }

  public let characters: String

  public init(_ raw: String) {
    let latin = Crockford.normalized(raw).filter { $0.isASCII && ($0.isLetter || $0.isNumber) }
    characters = latin
  }

  public var formatted: String {
    Crockford.grouped(characters, by: PairingCode.groupLength)
  }

  public var code: PairingCode? { PairingCode(typed: characters) }

  public var problem: Problem? {
    if characters.isEmpty { return .empty }
    if characters.contains("U") { return .containsU }
    let missing = PairingCode.length - characters.count
    if missing > 0 { return .missing(missing) }
    if missing < 0 { return .tooLong(characters.count) }
    return nil
  }
}
