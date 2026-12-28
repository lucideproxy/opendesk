import Foundation

public struct PairingPreview: Equatable, Sendable {
  public let host: PairedHost
  let id: Identifier
  let code: PairingCode
}

public enum PairingFailure: Error, Equatable, Sendable {
  case wrongCode
  case noSuchCode
  case expired
  case alreadyUsed
  case server(ServerFailure)

  init(_ failure: ServerFailure) {
    self =
      switch failure.reason {
      case .notFound: .noSuchCode
      case .expired: .expired
      case .conflict: .alreadyUsed
      default: .server(failure)
      }
  }
}

extension ServerClient {
  private struct LookupAnswer: Decodable {
    let pairingId: Identifier
    let machineId: Identifier
    let hostKey: PublicKey
    let name: String
    let platform: Platform
    let hostProof: Proof
  }

  private struct ClaimRequest: Encodable {
    let issuerKey: PublicKey
    let issuerKind = "device"
    let claimProof: Proof
  }

  private struct ClaimAnswer: Decodable {
    let machineId: Identifier
  }

  func lookUp(_ code: PairingCode) async throws(PairingFailure) -> PairingPreview {
    let answer: LookupAnswer
    do {
      answer = try await post("/api/pairings/lookup", ["lookup": code.lookup])
    } catch {
      throw PairingFailure(error)
    }
    let host = PairedHost(
      machineId: answer.machineId, hostKey: answer.hostKey, name: answer.name,
      platform: answer.platform)
    guard PairingProof(code: code).confirms(host, with: answer.hostProof) else {
      throw .wrongCode
    }
    return PairingPreview(host: host, id: answer.pairingId, code: code)
  }

  func claim(_ preview: PairingPreview, for issuer: PublicKey) async throws(PairingFailure) {
    let request = ClaimRequest(
      issuerKey: issuer,
      claimProof: PairingProof(code: preview.code).claim(preview.host, for: issuer))
    let answer: ClaimAnswer
    do {
      answer = try await post("/api/pairings/\(preview.id)/claim", request)
    } catch {
      throw PairingFailure(error)
    }
    guard answer.machineId == preview.host.machineId else { throw .server(.unreadable) }
  }
}
