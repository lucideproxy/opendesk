import Foundation
import Testing

@testable import OpenDeskKit

struct TrustFixtureTests {
  private struct Description: Decodable {
    struct Fields: Decodable {
      let kind: SignedDescription.Kind
      let machineId: Identifier
      let sessionId: Identifier
      let attempt: Int
      let challenge: Challenge
      let sdp: String
    }

    let name: String
    let publicKey: PublicKey
    let description: Fields
    let signature: Signature
    let valid: Bool

    var signed: SignedDescription {
      SignedDescription(
        kind: description.kind, machineId: description.machineId,
        sessionId: description.sessionId, attempt: description.attempt,
        challenge: description.challenge, sdp: description.sdp)
    }
  }

  private struct Fingerprint: Decodable {
    let publicKey: PublicKey
    let fingerprint: String
  }

  private struct Pairing: Decodable {
    struct Host: Decodable {
      let machineId: Identifier
      let hostKey: PublicKey
      let name: String
      let platform: Platform
    }

    struct Claim: Decodable {
      let issuerKey: PublicKey
    }

    let printed: String
    let typed: [String]
    let host: Host
    let hostProof: Proof
    let claim: Claim
    let claimProof: Proof
  }

  @Test func onlyTheMachinesOwnSignatureOverThisSessionCounts() throws {
    let descriptions: [Description] = try Fixtures.read("descriptions")
    #expect(descriptions.count == 7)
    for example in descriptions {
      #expect(
        example.signed.isSigned(by: example.publicKey, with: example.signature) == example.valid,
        "\(example.name)")
    }
  }

  @Test func ourOwnSignaturesAreAccepted() throws {
    let descriptions: [Description] = try Fixtures.read("descriptions")
    let key = SigningKey()
    let description = try #require(descriptions.first).signed
    let signature = try description.signature(by: key)
    #expect(description.isSigned(by: key.publicKey, with: signature))
    #expect(!description.isSigned(by: SigningKey().publicKey, with: signature))
  }

  @Test func fingerprintsMatch() throws {
    for example in try Fixtures.read("fingerprints", as: [Fingerprint].self) {
      #expect(example.publicKey.fingerprint == example.fingerprint)
    }
  }

  @Test func pairingProofsMatch() throws {
    let pairing: Pairing = try Fixtures.read("pairing")
    let host = PairedHost(
      machineId: pairing.host.machineId, hostKey: pairing.host.hostKey, name: pairing.host.name,
      platform: pairing.host.platform)
    for typed in pairing.typed + [pairing.printed] {
      let code = try #require(PairingCode(typed: typed))
      #expect(code.printed == pairing.printed)
      let proof = PairingProof(code: code)
      #expect(proof.confirms(host, with: pairing.hostProof))
      #expect(proof.claim(host, for: pairing.claim.issuerKey) == pairing.claimProof)
    }
  }

  @Test func aMachineThatDoesNotKnowTheCodeIsRefused() throws {
    let pairing: Pairing = try Fixtures.read("pairing")
    let proof = PairingProof(code: try #require(PairingCode(typed: pairing.printed)))
    let swapped = PairedHost(
      machineId: pairing.host.machineId, hostKey: SigningKey().publicKey,
      name: pairing.host.name, platform: pairing.host.platform)
    let renamed = PairedHost(
      machineId: pairing.host.machineId, hostKey: pairing.host.hostKey, name: "Another",
      platform: pairing.host.platform)
    #expect(!proof.confirms(swapped, with: pairing.hostProof))
    #expect(!proof.confirms(renamed, with: pairing.hostProof))
  }
}
