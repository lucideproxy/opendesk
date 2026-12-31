import Foundation
import Testing

@testable import OpenDeskKit

@MainActor
struct DeviceKeyTests {
  private struct Pairing: Decodable {
    let printed: String
    let host: JSONValue
    let hostProof: String
  }

  private let stage: AccountStage

  init() throws {
    stage = try AccountStage()
  }

  private func machine(_ json: JSONValue) throws -> Machine {
    let decoder = JSONDecoder()
    decoder.dateDecodingStrategy = .millisecondsSince1970
    return try decoder.decode(Machine.self, from: Data(json.text.utf8))
  }

  private func offerPairing() throws -> (PairingCode, Identifier, PublicKey) {
    let pairing: Pairing = try Fixtures.read("pairing")
    guard case .object(var found) = pairing.host else { throw InvalidMessage("not a host") }
    found["pairingId"] = .string("pairing_0123456789AB")
    found["hostProof"] = .string(pairing.hostProof)
    stage.server.on("POST /api/pairings/lookup") { [found] _ in
      FakeServer.Answer(body: .object(found))
    }
    return (
      try #require(PairingCode(typed: pairing.printed)),
      try #require(pairing.host.string("machineId").flatMap(Identifier.init)),
      try #require(pairing.host.string("hostKey").flatMap(PublicKey.init))
    )
  }

  @Test func theKeyIsRegisteredOncePerSignInWithAProofForThisServer() async throws {
    let account = try await stage.signedIn()
    async let first: Void = account.register()
    async let second: Void = account.register()
    _ = try await (first, second)
    let calls = stage.server.calls(to: "POST /api/devices")
    #expect(calls.count == 1)
    let call = try #require(calls.first)
    #expect(call.body.string("label") == "OpenDesk on iPhone")
    let verifier = TokenVerifier(
      kind: "key", issuer: try #require(account.deviceKey), audience: "https://desk.example.com",
      now: Date())
    #expect(verifier.accepts(try #require(call.body.string("proof"))))
  }

  @Test func aFailedRegistrationIsTriedAgain() async throws {
    let account = try await stage.signedIn()
    stage.server.on("POST /api/devices") { _ in FakeServer.refusal(500, "internal") }
    await #expect(throws: ServerFailure.self) { try await account.register() }
    stage.server.on("POST /api/devices") { _ in FakeServer.Answer(status: 201) }
    try await account.register()
    #expect(stage.server.calls(to: "POST /api/devices").count == 2)
  }

  @Test func aNewPasswordRegistersTheKeyWithTheNewSession() async throws {
    let account = try await stage.signedIn()
    try await account.register()
    stage.server.on("POST /api/auth/change-password") { _ in
      FakeServer.Answer(cookie: "token=changed; Path=/")
    }
    stage.server.on("GET /api/auth/get-session") { _ in FakeServer.session("session-2") }
    try await account.changePassword(from: "a long password", to: "another password")
    let change = try #require(stage.server.calls(to: "POST /api/auth/change-password").first)
    #expect(change.body.bool("revokeOtherSessions") == true)
    #expect(account.login?.sessionId == "session-2")
    let registrations = stage.server.calls(to: "POST /api/devices")
    #expect(registrations.count == 2)
    #expect(registrations.last?.headers["Cookie"] == "token=changed")
  }

  @Test func aNewPasswordCountsEvenWhenTheKeyIsRegisteredLater() async throws {
    let account = try await stage.signedIn()
    stage.server.on("POST /api/auth/change-password") { _ in FakeServer.Answer() }
    stage.server.on("GET /api/auth/get-session") { _ in FakeServer.session("session-2") }
    stage.server.on("POST /api/devices") { _ in throw URLError(.networkConnectionLost) }
    try await account.changePassword(from: "a long password", to: "another password")
    stage.server.on("POST /api/devices") { _ in FakeServer.Answer(status: 201) }
    try await account.register()
    #expect(stage.server.calls(to: "POST /api/devices").count == 2)
  }

  @Test func aMachinesFirstKeyIsKeptEvenWhenTheServerNamesAnother() async throws {
    let account = try await stage.signedIn()
    let id = Identifier.random()
    let (first, second) = (SigningKey().publicKey, SigningKey().publicKey)
    let original = try machine(FakeServer.machine(id, key: first))
    let swapped = try machine(FakeServer.machine(id, key: second))
    #expect(account.sessionHost(for: original)?.key == first)
    #expect(account.sessionHost(for: swapped)?.key == first)
    #expect(stage.launch().sessionHost(for: swapped)?.key == first)
  }

  @Test func pairingTrustsTheKeyTheCodeVouchedFor() async throws {
    let account = try await stage.signedIn()
    let (code, id, hostKey) = try offerPairing()
    stage.server.on("POST /api/pairings/pairing_0123456789AB/claim") { _ in
      FakeServer.Answer(body: .object(["machineId": .string(id.text)]))
    }
    let preview = try await account.lookUp(code)
    #expect(preview.host.name == "Büro Mac")
    #expect(stage.server.calls.last?.body == .object(["lookup": .string("ABCDE")]))
    try await account.pair(preview)
    let claim = try #require(stage.server.calls.last)
    let deviceKey = try #require(account.deviceKey)
    #expect(claim.body.string("issuerKey") == deviceKey.text)
    #expect(
      claim.body.string("claimProof")
        == PairingProof(code: code).claim(preview.host, for: deviceKey).text)
    let swapped = try machine(FakeServer.machine(id, key: SigningKey().publicKey))
    #expect(account.sessionHost(for: swapped)?.key == hostKey)
  }

  @Test func aPairingWhoseAnswerWasLostCanBeRepeated() async throws {
    let account = try await stage.signedIn()
    let (code, id, hostKey) = try offerPairing()
    let claim = "POST /api/pairings/pairing_0123456789AB/claim"
    let preview = try await account.lookUp(code)
    stage.server.on(claim) { _ in throw URLError(.networkConnectionLost) }
    await #expect(throws: PairingFailure.server(.unreachable)) { try await account.pair(preview) }
    stage.server.on(claim) { _ in FakeServer.refusal(409, "conflict") }
    stage.server.on("GET /api/machines") { _ in
      FakeServer.Answer(body: .array([FakeServer.machine(id, key: hostKey)]))
    }
    try await account.pair(preview)
    let swapped = try machine(FakeServer.machine(id, key: SigningKey().publicKey))
    #expect(account.sessionHost(for: swapped)?.key == hostKey)
  }

  @Test func aPairingSomeoneElseClaimedIsRefused() async throws {
    let account = try await stage.signedIn()
    let (code, id, _) = try offerPairing()
    stage.server.on("POST /api/pairings/pairing_0123456789AB/claim") { _ in
      FakeServer.refusal(409, "conflict")
    }
    let preview = try await account.lookUp(code)
    let others = [
      [], [FakeServer.machine(.random(), key: preview.host.hostKey)],
      [FakeServer.machine(id, key: SigningKey().publicKey)],
    ]
    for machines in others {
      stage.server.on("GET /api/machines") { _ in FakeServer.Answer(body: .array(machines)) }
      await #expect(throws: PairingFailure.alreadyUsed) { try await account.pair(preview) }
    }
  }

  @Test func aServerThatSwapsTheMachineIsCaught() async throws {
    let account = try await stage.signedIn()
    let pairing: Pairing = try Fixtures.read("pairing")
    guard case .object(var found) = pairing.host else { return }
    found["pairingId"] = .string("pairing_0123456789AB")
    found["hostProof"] = .string(pairing.hostProof)
    found["hostKey"] = .string(SigningKey().publicKey.text)
    stage.server.on("POST /api/pairings/lookup") { [found] _ in
      FakeServer.Answer(body: .object(found))
    }
    await #expect(throws: PairingFailure.wrongCode) {
      try await account.lookUp(try #require(PairingCode(typed: pairing.printed)))
    }
  }

  @Test(arguments: [
    (404, PairingFailure.noSuchCode), (409, .alreadyUsed), (410, .expired),
  ])
  func pairingRefusalsAreTold(status: Int, failure: PairingFailure) async throws {
    let account = try await stage.signedIn()
    stage.server.on("POST /api/pairings/lookup") { _ in FakeServer.refusal(status, "x") }
    await #expect(throws: failure) {
      try await account.lookUp(try #require(PairingCode(typed: "ABCDE-01234-56789-FGHJK")))
    }
  }

  private func device(_ key: PublicKey) -> JSONValue {
    .object([
      "key": .string(key.text), "label": .string("Safari on macOS"), "createdAt": .number(1),
    ])
  }

  @Test func aFullAccountCanMakeRoomForThisDevice() async throws {
    let account = try await stage.signedIn()
    let (own, other) = (try #require(account.deviceKey), SigningKey().publicKey)
    stage.server.on("POST /api/devices") { _ in FakeServer.refusal(409, "conflict") }
    stage.server.on("GET /api/devices") { [self] _ in
      FakeServer.Answer(body: .array([device(other)]))
    }
    stage.server.on("DELETE /api/devices/\(other)") { [self] _ in
      stage.server.on("POST /api/devices") { _ in FakeServer.Answer(status: 201) }
      stage.server.on("GET /api/devices") { [self] _ in
        FakeServer.Answer(body: .array([device(own)]))
      }
      return FakeServer.Answer()
    }
    let list = DeviceList(account: account)
    await list.refresh()
    #expect(list.failure == nil)
    let devices = try #require(list.devices)
    #expect(devices.map(list.isThisDevice) == [false])
    try await list.remove(devices[0])
    #expect(list.devices?.map(list.isThisDevice) == [true])
    #expect(stage.server.calls(to: "POST /api/devices").count == 2)
    #expect(account.phase == .signedIn)
  }

  @Test(arguments: [401, 403, 500])
  func otherRegistrationRefusalsStillStopTheList(status: Int) async throws {
    let account = try await stage.signedIn()
    stage.server.on("POST /api/devices") { _ in FakeServer.refusal(status, "x") }
    if status == 401 {
      stage.server.on("GET /api/auth/get-session") { _ in FakeServer.Answer(body: .null) }
    }
    let list = DeviceList(account: account)
    await list.refresh()
    #expect(list.failure != nil)
    #expect(list.devices == nil)
    #expect(stage.server.calls(to: "GET /api/devices").isEmpty)
    #expect(account.phase == (status == 401 ? .signedOut : .signedIn))
  }

  @Test func removingThisDeviceSignsOutAndRemovingAnotherDoesNot() async throws {
    let account = try await stage.signedIn()
    let other = SigningKey().publicKey
    let own = try #require(account.deviceKey)
    stage.server.on("GET /api/devices") { _ in
      FakeServer.Answer(body: .array([device(own), device(other)]))
    }
    stage.server.on("DELETE /api/devices/\(other)") { _ in FakeServer.Answer(status: 200) }
    stage.server.on("POST /api/auth/sign-out") { _ in FakeServer.Answer() }
    let list = DeviceList(account: account)
    await list.refresh()
    let devices = try #require(list.devices)
    #expect(devices.map(list.isThisDevice) == [true, false])
    try await list.remove(devices[1])
    #expect(list.devices?.count == 1)
    #expect(account.phase == .signedIn)
    try await list.remove(devices[0])
    #expect(account.phase == .signedOut)
  }
}
