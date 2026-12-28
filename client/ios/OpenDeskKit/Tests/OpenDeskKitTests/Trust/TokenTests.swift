import Foundation
import Testing

@testable import OpenDeskKit

struct TokenTests {
  private struct Fixture: Decodable {
    struct Identity: Decodable {
      let seed: String
      let publicKey: PublicKey
    }

    struct Example: Decodable {
      let name: String
      let kind: String
      let issuerKey: PublicKey
      let audience: String
      let token: String
      let valid: Bool
    }

    let now: Double
    let identities: [String: Identity]
    let cases: [Example]
  }

  private let fixture: Fixture

  init() throws {
    fixture = try Fixtures.read("tokens")
  }

  @Test func theTestsVerifierAgreesWithTheFixture() {
    #expect(fixture.cases.count == 20)
    for example in fixture.cases {
      let verifier = TokenVerifier(
        kind: example.kind, issuer: example.issuerKey, audience: example.audience,
        now: Date(timeIntervalSince1970: fixture.now))
      #expect(verifier.accepts(example.token) == example.valid, "\(example.name)")
    }
  }

  @Test func seedsGiveTheirPublicKeys() throws {
    for identity in fixture.identities.values {
      let seed = try #require(Base64URL.decode(identity.seed))
      let key = try #require(SigningKey(seed: seed))
      #expect(key.publicKey == identity.publicKey)
      #expect(key.seed == seed)
    }
  }

  @Test func ourGrantsAreAcceptedAndExpire() throws {
    let key = SigningKey()
    let machine = Identifier.random()
    let now = Date(timeIntervalSince1970: fixture.now)
    let grant = try TokenSigner(key: key).grant(
      GrantRequest(
        machineId: machine, viewerKey: SigningKey().publicKey, permissions: [.view, .control]),
      userId: "user-1", at: now)
    func accepted(after seconds: Double) -> Bool {
      TokenVerifier(
        kind: "grant", issuer: key.publicKey, audience: machine.text,
        now: now.addingTimeInterval(seconds)
      ).accepts(grant.token)
    }
    #expect(grant.canControl)
    #expect(grant.renewAt == now.addingTimeInterval(90))
    #expect(accepted(after: 0))
    #expect(accepted(after: 119))
    #expect(!accepted(after: 181))
  }

  @Test func aViewOnlyGrantSaysSo() throws {
    let grant = try TokenSigner(key: SigningKey()).grant(
      GrantRequest(
        machineId: .random(), viewerKey: SigningKey().publicKey, permissions: [.view]),
      userId: "user-1", at: Date())
    #expect(!grant.canControl)
  }

  @Test func ourKeyProofIsForOneServerOnly() throws {
    let key = SigningKey()
    let now = Date(timeIntervalSince1970: fixture.now)
    let proof = try TokenSigner(key: key).keyProof(
      for: ServerAddress(typed: "desk.example.com"), at: now)
    func accepted(by origin: String) -> Bool {
      TokenVerifier(kind: "key", issuer: key.publicKey, audience: origin, now: now)
        .accepts(proof)
    }
    #expect(accepted(by: "https://desk.example.com"))
    #expect(!accepted(by: "https://other.example.com"))
  }
}
