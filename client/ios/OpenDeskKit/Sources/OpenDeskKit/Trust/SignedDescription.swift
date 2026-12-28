public struct SignedDescription: Equatable, Sendable {
  public enum Kind: String, Codable, Sendable {
    case offer, answer
  }

  public let kind: Kind
  public let machineId: Identifier
  public let sessionId: Identifier
  public let attempt: Int
  public let challenge: Challenge
  public let sdp: String

  public init(
    kind: Kind, machineId: Identifier, sessionId: Identifier, attempt: Int, challenge: Challenge,
    sdp: String
  ) {
    self.kind = kind
    self.machineId = machineId
    self.sessionId = sessionId
    self.attempt = attempt
    self.challenge = challenge
    self.sdp = sdp
  }

  private var signedText: String {
    [
      "opendesk.sdp.v1", kind.rawValue, machineId.text, sessionId.text, String(attempt),
      challenge.text, sdp,
    ].joined(separator: "\n")
  }

  public func signature(by key: SigningKey) throws -> Signature {
    try key.sign(signedText)
  }

  public func isSigned(by key: PublicKey, with signature: Signature) -> Bool {
    key.verifies(signature, of: signedText)
  }
}
