import Foundation

public enum Permission: String, Codable, Sendable {
  case view, control
}

public struct Grant: Equatable, Sendable {
  public let token: String
  public let canControl: Bool
  public let renewAt: Date

  public init(token: String, canControl: Bool, renewAt: Date) {
    self.token = token
    self.canControl = canControl
    self.renewAt = renewAt
  }
}

public struct GrantRequest: Sendable {
  public let machineId: Identifier
  public let viewerKey: PublicKey
  public let permissions: [Permission]

  public init(machineId: Identifier, viewerKey: PublicKey, permissions: [Permission]) {
    self.machineId = machineId
    self.viewerKey = viewerKey
    self.permissions = permissions
  }
}

public struct TokenSigner: Sendable {
  static let lifetime: TimeInterval = 120
  static let renewalMargin: TimeInterval = 30

  private let key: SigningKey

  public init(key: SigningKey) {
    self.key = key
  }

  public func grant(_ request: GrantRequest, userId: String, at now: Date) throws -> Grant {
    let claims = GrantClaims(
      times: TokenTimes(issuedAt: now), iss: key.publicKey, sub: userId, aud: request.machineId,
      vk: request.viewerKey, perm: request.permissions)
    return Grant(
      token: try sign(type: "opendesk-grant+jwt", claims),
      canControl: request.permissions.contains(.control),
      renewAt: now.addingTimeInterval(Self.lifetime - Self.renewalMargin))
  }

  public func keyProof(for server: ServerAddress, at now: Date) throws -> String {
    let claims = KeyClaims(
      times: TokenTimes(issuedAt: now), iss: key.publicKey, aud: server.origin)
    return try sign(type: "opendesk-key+jwt", claims)
  }

  private func sign(type: String, _ claims: some Encodable) throws -> String {
    let encoder = JSONEncoder()
    encoder.outputFormatting = .withoutEscapingSlashes
    let header = Base64URL.encode(try encoder.encode(["alg": "EdDSA", "typ": type]))
    let payload = Base64URL.encode(try encoder.encode(claims))
    let signed = "\(header).\(payload)"
    return "\(signed).\(try key.sign(signed).text)"
  }
}

private struct TokenTimes {
  let iat: Int
  let exp: Int
  let jti = Identifier.random()

  init(issuedAt now: Date) {
    iat = Int(now.timeIntervalSince1970)
    exp = iat + Int(TokenSigner.lifetime)
  }
}

private struct GrantClaims: Encodable {
  let v = 1
  let iss: PublicKey
  let sub: String
  let aud: Identifier
  let vk: PublicKey
  let perm: [Permission]
  let iat: Int
  let exp: Int
  let jti: Identifier

  init(
    times: TokenTimes, iss: PublicKey, sub: String, aud: Identifier, vk: PublicKey,
    perm: [Permission]
  ) {
    self.iss = iss
    self.sub = sub
    self.aud = aud
    self.vk = vk
    self.perm = perm
    iat = times.iat
    exp = times.exp
    jti = times.jti
  }
}

private struct KeyClaims: Encodable {
  let v = 1
  let iss: PublicKey
  let aud: String
  let iat: Int
  let exp: Int
  let jti: Identifier

  init(times: TokenTimes, iss: PublicKey, aud: String) {
    self.iss = iss
    self.aud = aud
    iat = times.iat
    exp = times.exp
    jti = times.jti
  }
}
