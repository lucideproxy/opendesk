import CryptoKit
import Foundation

public struct SigningKey: Sendable {
  private let key: Curve25519.Signing.PrivateKey

  public init() {
    key = Curve25519.Signing.PrivateKey()
  }

  public init?(seed: Data) {
    guard let key = try? Curve25519.Signing.PrivateKey(rawRepresentation: seed) else {
      return nil
    }
    self.key = key
  }

  public var seed: Data { key.rawRepresentation }

  public var publicKey: PublicKey { PublicKey(bytes: key.publicKey.rawRepresentation) }

  func sign(_ text: String) throws -> Signature {
    Signature(bytes: try key.signature(for: Data(text.utf8)))
  }
}

extension PublicKey {
  func verifies(_ signature: Signature, of text: String) -> Bool {
    guard let key = try? Curve25519.Signing.PublicKey(rawRepresentation: bytes) else {
      return false
    }
    return key.isValidSignature(signature.bytes, for: Data(text.utf8))
  }

  public var fingerprint: String {
    let digits = 12
    let leading = SHA256.hash(data: bytes).prefix(8).reduce(UInt64(0)) { $0 << 8 | UInt64($1) }
    let characters = (0..<digits).map { index in
      Crockford.alphabet[Int(leading >> (59 - 5 * index) & 31)]
    }
    return Crockford.grouped(String(characters), by: 4)
  }
}
