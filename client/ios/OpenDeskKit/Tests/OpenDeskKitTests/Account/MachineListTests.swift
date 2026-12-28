import Foundation
import Testing

@testable import OpenDeskKit

@MainActor
struct MachineListTests {
  @Test func machinesAreListedRenamedAndRemoved() async throws {
    let stage = try AccountStage()
    let account = try await stage.signedIn()
    let id = Identifier.random()
    let key = SigningKey().publicKey
    stage.server.on("GET /api/machines") { _ in
      FakeServer.Answer(body: .array([FakeServer.machine(id, key: key)]))
    }
    stage.server.on("PATCH /api/machines/\(id)") { call in
      FakeServer.Answer(
        body: FakeServer.machine(id, key: key, name: call.body.string("name") ?? ""))
    }
    stage.server.on("DELETE /api/machines/\(id)") { _ in FakeServer.Answer() }
    let list = MachineList(account: account)
    await list.refresh()
    let machine = try #require(list.machines?.first)
    #expect(machine.isOnline)
    #expect(machine.platform == .windows)
    #expect(machine.lastSeenAt == Date(timeIntervalSince1970: 1_798_000_000))
    try await list.rename(machine, to: try #require(MachineName("  Attic ")))
    #expect(list.machines?.first?.name == "Attic")
    try await list.remove(machine)
    #expect(list.machines?.isEmpty == true)
  }

  @Test func aFailedRefreshKeepsWhatWasShown() async throws {
    let stage = try AccountStage()
    let account = try await stage.signedIn()
    stage.server.on("GET /api/machines") { _ in FakeServer.Answer(body: .array([])) }
    let list = MachineList(account: account)
    await list.refresh()
    stage.server.isReachable = false
    await list.refresh()
    #expect(list.machines?.isEmpty == true)
    #expect(list.failure == .unreachable)
    stage.server.isReachable = true
    await list.refresh()
    #expect(list.failure == nil)
  }

  @Test func namesFollowTheServersRules() {
    #expect(MachineName("   ") == nil)
    #expect(MachineName("a\u{7}b") == nil)
    #expect(MachineName(String(repeating: "a", count: 65)) == nil)
    #expect(MachineName(" Büro ")?.text == "Büro")
  }
}
