import Foundation

@testable import OpenDeskKit

struct TokenVerifier {
  static let tolerance = 60.0

  let kind: String
  let issuer: PublicKey
  let audience: String
  let now: Date

  func accepts(_ token: String) -> Bool {
    let parts = token.split(separator: ".", omittingEmptySubsequences: false).map(String.init)
    guard parts.count == 3, let signature = Signature(parts[2]),
      let header = Self.fields(parts[0]), let claims = Self.fields(parts[1]),
      header
        == .object([
          "alg": .string("EdDSA"), "typ": .string("opendesk-\(kind)+jwt"),
        ]),
      issuer.verifies(signature, of: "\(parts[0]).\(parts[1])")
    else { return false }
    return claims.string("iss") == issuer.text && claims.string("aud") == audience
      && claims.number("v") == 1 && isTimely(claims) && isComplete(claims)
  }

  private func isTimely(_ claims: JSONValue) -> Bool {
    guard let issuedAt = claims.number("iat"), let expiresAt = claims.number("exp") else {
      return false
    }
    let seconds = now.timeIntervalSince1970
    return expiresAt - issuedAt <= 300 && expiresAt > issuedAt
      && issuedAt <= seconds + Self.tolerance && expiresAt > seconds - Self.tolerance
  }

  private func isComplete(_ claims: JSONValue) -> Bool {
    guard claims.string("jti").flatMap(Identifier.init) != nil else { return false }
    guard kind == "grant" else { return true }
    guard case .array(let permissions) = claims["perm"] else { return false }
    return permissions.contains(.string("view")) && claims.string("sub")?.isEmpty == false
      && claims.string("vk").flatMap(PublicKey.init) != nil
  }

  private static func fields(_ part: String) -> JSONValue? {
    Base64URL.decode(part).flatMap { try? JSONDecoder().decode(JSONValue.self, from: $0) }
  }
}
