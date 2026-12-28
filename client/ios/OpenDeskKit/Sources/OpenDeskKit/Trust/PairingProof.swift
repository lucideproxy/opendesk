import CryptoKit
import Foundation

public struct PairedHost: Equatable, Sendable {
  public let machineId: Identifier
  public let hostKey: PublicKey
  public let name: String
  public let platform: Platform

  public init(machineId: Identifier, hostKey: PublicKey, name: String, platform: Platform) {
    self.machineId = machineId
    self.hostKey = hostKey
    self.name = name
    self.platform = platform
  }
}

public struct PairingProof {
  private let key: SymmetricKey

  public init(code: PairingCode) {
    key = HKDF<SHA256>.deriveKey(
      inputKeyMaterial: SymmetricKey(data: Data(code.secret.utf8)),
      salt: Data("opendesk.pair.v1".utf8),
      info: Data(code.lookup.utf8),
      outputByteCount: 32)
  }

  public func confirms(_ host: PairedHost, with proof: Proof) -> Bool {
    HMAC<SHA256>.isValidAuthenticationCode(
      proof.bytes,
      authenticating: Self.message([
        "host", host.machineId.text, host.hostKey.text, host.name, host.platform.rawValue,
      ]),
      using: key)
  }

  public func claim(_ host: PairedHost, for issuer: PublicKey) -> Proof {
    let code = HMAC<SHA256>.authenticationCode(
      for: Self.message([
        "claim", host.machineId.text, host.hostKey.text, issuer.text, "device",
      ]),
      using: key)
    return Proof(bytes: Data(code))
  }

  private static func message(_ parts: [String]) -> Data {
    Data(parts.joined(separator: "\n").utf8)
  }
}
