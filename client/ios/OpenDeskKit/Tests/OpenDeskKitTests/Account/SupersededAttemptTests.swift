import Foundation
import Testing

@testable import OpenDeskKit

@MainActor
struct SupersededAttemptTests {
  private let stage: AccountStage

  init() throws {
    stage = try AccountStage()
  }

  @Test(arguments: [200, 500])
  func aLateLookupDoesNotReplaceTheNewerServer(status: Int) async throws {
    let account = stage.launch()
    let lookup = stage.server.hold("GET /api/config", at: "old.example.com")
    stage.server.on("GET /api/config") { call in
      call.host == "old.example.com" && status != 200
        ? FakeServer.refusal(status, "internal")
        : FakeServer.configuration(signup: call.host == "old.example.com", email: false)
    }
    let late = Task { try await account.choose(server: "old.example.com") }
    await lookup.reached()
    try await account.choose(server: "desk.example.com")
    lookup.release()
    await #expect(throws: Account.ServerChoiceFailure.superseded) { try await late.value }
    #expect(account.address == stage.server.address)
    #expect(account.configuration?.isSignupOpen == false)
    _ = try await account.signIn(email: "person@example.com", password: "a long password")
    let hosts = stage.server.calls(to: "POST /api/auth/sign-in/email").map(\.host)
    #expect(hosts == ["desk.example.com"])
    #expect(stage.launch().address == stage.server.address)
  }

  @Test(arguments: ["POST /api/auth/sign-in/email", "GET /api/auth/get-session"])
  func choosingAnotherServerDropsAPendingSignIn(route: String) async throws {
    let account = stage.launch()
    try await account.choose(server: "old.example.com")
    let answer = stage.server.hold(route, at: "old.example.com")
    let late = Task {
      try await account.signIn(email: "person@example.com", password: "a long password")
    }
    await answer.reached()
    try await account.choose(server: "desk.example.com")
    answer.release()
    await #expect(throws: Account.SignInFailure.superseded) { try await late.value }
    #expect(account.phase == .signedOut)
    #expect(account.address == stage.server.address)
    #expect(stage.secrets.isEmpty)
  }

  @Test(arguments: ["POST /api/auth/sign-up/email", "GET /api/config"])
  func choosingAnotherServerDropsAPendingSignUp(route: String) async throws {
    let account = stage.launch()
    stage.server.on("POST /api/auth/sign-up/email") { _ in FakeServer.Answer() }
    stage.server.on("GET /api/config") { call in
      FakeServer.configuration(signup: call.host == "old.example.com", email: false)
    }
    try await account.choose(server: "old.example.com")
    let answer = stage.server.hold(route, at: "old.example.com")
    let late = Task {
      try await account.createAccount(
        name: "Person", email: "person@example.com", password: "a long password")
    }
    await answer.reached()
    try await account.choose(server: "desk.example.com")
    answer.release()
    await #expect(throws: Account.SignInFailure.superseded) { try await late.value }
    #expect(account.configuration?.isSignupOpen == false)
    #expect(stage.secrets.isEmpty)
  }

  @Test func theNewerSignInKeepsItsOwnSession() async throws {
    let account = stage.launch()
    try await account.choose(server: "desk.example.com")
    stage.server.on("POST /api/auth/sign-in/email") { call in
      let name = call.body.string("email") == "first@example.com" ? "first" : "second"
      return FakeServer.Answer(cookie: "token=\(name); Path=/")
    }
    stage.server.on("GET /api/auth/get-session") { call in
      FakeServer.session(call.headers["Cookie"] ?? "none")
    }
    let firstAnswer = stage.server.hold("POST /api/auth/sign-in/email")
    let first = Task {
      try await account.signIn(email: "first@example.com", password: "a long password")
    }
    await firstAnswer.reached()
    let session = stage.server.hold("GET /api/auth/get-session")
    let second = Task {
      try await account.signIn(email: "second@example.com", password: "a long password")
    }
    await session.reached()
    firstAnswer.release()
    await #expect(throws: Account.SignInFailure.superseded) { try await first.value }
    session.release()
    #expect(try await second.value == .signedIn)
    #expect(account.login?.sessionId == "token=second")
    let next = stage.launch()
    await next.confirmSession()
    #expect(stage.server.calls.last?.headers["Cookie"] == "token=second")
  }
}
