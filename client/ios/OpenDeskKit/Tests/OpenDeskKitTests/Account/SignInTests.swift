import Foundation
import Security
import Testing

@testable import OpenDeskKit

@MainActor
struct SignInTests {
  private let stage: AccountStage

  init() throws {
    stage = try AccountStage()
  }

  @Test func signingInKeepsTheSessionInTheSecretStoreOnly() async throws {
    let account = try await stage.signedIn()
    #expect(account.phase == .signedIn)
    #expect(account.login?.email == "person@example.com")
    #expect(!stage.secrets.isEmpty)
    #expect(!stage.storedPreferences.contains("first"))
    #expect(stage.storedPreferences.contains("desk.example.com"))
  }

  @Test func onlyWritesCarryTheServersOrigin() async throws {
    _ = try await stage.signedIn()
    let signIn = try #require(stage.server.calls(to: "POST /api/auth/sign-in/email").first)
    #expect(signIn.headers["Origin"] == "https://desk.example.com")
    #expect(signIn.headers["Cookie"] == nil)
    #expect(signIn.body.string("password") == "a long password")
    let session = try #require(stage.server.calls(to: "GET /api/auth/get-session").first)
    #expect(session.headers["Origin"] == nil)
    #expect(session.headers["Cookie"] == "token=first")
  }

  @Test func spacesAroundTheAddressAreNotSent() async throws {
    let account = stage.launch()
    try await account.choose(server: "desk.example.com")
    let routes = ["request-password-reset", "send-verification-email", "sign-up/email"]
      .map { "POST /api/auth/\($0)" }
    for route in routes { stage.server.on(route) { _ in FakeServer.Answer() } }
    let typed = " person@example.com\n"
    try await account.requestPasswordReset(for: typed)
    try await account.resendConfirmation(to: typed)
    stage.server.on("GET /api/config") { _ in FakeServer.configuration(signup: true, email: true) }
    _ = try await account.createAccount(name: "Person", email: typed, password: "a long password")
    _ = try await account.signIn(email: typed, password: "a long password")
    for route in routes + ["POST /api/auth/sign-in/email"] {
      let call = try #require(stage.server.calls(to: route).first)
      #expect(call.body.string("email") == "person@example.com", "\(route)")
    }
  }

  @Test func theNextLaunchIsStillSignedIn() async throws {
    let key = try await stage.signedIn().deviceKey
    stage.server.isReachable = false
    let account = stage.launch()
    #expect(account.phase == .signedIn)
    #expect(account.deviceKey == key)
    await account.confirmSession()
    #expect(account.phase == .signedIn)
  }

  @Test func aReinstalledAppStartsSignedOut() async throws {
    _ = try await stage.signedIn()
    stage.preferences.removeObject(forKey: "installed")
    #expect(stage.launch().phase == .signedOut)
    #expect(stage.secrets.isEmpty)
  }

  @Test func aLockedDeviceIsAskedAgainInsteadOfSigningOut() async throws {
    _ = try await stage.signedIn()
    stage.secrets.fail(with: errSecInteractionNotAllowed)
    let account = stage.launch()
    #expect(account.phase == .locked)
    stage.secrets.fail(with: nil)
    account.restore()
    #expect(account.phase == .signedIn)
  }

  @Test func aSignInThatCannotBeStoredFails() async throws {
    let account = stage.launch()
    try await account.choose(server: "desk.example.com")
    stage.secrets.fail(with: errSecNotAvailable)
    await #expect(throws: Account.SignInFailure.storage) {
      try await account.signIn(email: "person@example.com", password: "a long password")
    }
    #expect(account.phase == .signedOut)
  }

  @Test func aSessionTheServerEndedSignsOutHere() async throws {
    let account = try await stage.signedIn()
    stage.server.on("GET /api/machines") { _ in FakeServer.refusal(401, "unauthorized") }
    stage.server.on("GET /api/auth/get-session") { _ in FakeServer.Answer(body: .null) }
    let machines = MachineList(account: account)
    await machines.refresh()
    #expect(account.phase == .signedOut)
    #expect(account.deviceKey == nil)
    #expect(stage.secrets.isEmpty)
  }

  @Test func aRenewedCookieReplacesTheOldOne() async throws {
    let account = try await stage.signedIn()
    stage.server.on("GET /api/auth/get-session") { _ in
      var answer = FakeServer.session("session-1")
      answer.cookie = "token=second; Path=/; HttpOnly"
      return answer
    }
    await account.confirmSession()
    let next = stage.launch()
    await next.confirmSession()
    #expect(stage.server.calls.last?.headers["Cookie"] == "token=second")
  }

  @Test func anUnconfirmedAddressGetsAnotherMail() async throws {
    let account = stage.launch()
    stage.server.on("POST /api/auth/sign-in/email") { _ in
      FakeServer.Answer(
        status: 403,
        body: .object(["code": .string("EMAIL_NOT_VERIFIED"), "message": .string("no")]))
    }
    stage.server.on("POST /api/auth/send-verification-email") { _ in FakeServer.Answer() }
    try await account.choose(server: "desk.example.com")
    let outcome = try await account.signIn(email: "person@example.com", password: "password")
    #expect(outcome == .needsConfirmation)
    #expect(stage.server.calls(to: "POST /api/auth/send-verification-email").count == 1)
    #expect(account.phase == .signedOut)
  }

  @Test func aSignupThatJustClosedSaysSo() async throws {
    let account = stage.launch()
    try await account.choose(server: "desk.example.com")
    stage.server.on("POST /api/auth/sign-up/email") { _ in FakeServer.refusal(403, "forbidden") }
    stage.server.on("GET /api/config") { _ in
      FakeServer.configuration(signup: false, email: false)
    }
    await #expect(throws: Account.SignInFailure.signupClosed) {
      try await account.createAccount(
        name: "Person", email: "person@example.com", password: "a long password")
    }
    #expect(account.configuration?.isSignupOpen == false)
  }

  @Test func anUnreachableServerIsNotChosen() async throws {
    stage.server.isReachable = false
    let account = stage.launch()
    await #expect(throws: Account.ServerChoiceFailure.server(.unreachable)) {
      try await account.choose(server: "desk.example.com")
    }
    await #expect(throws: Account.ServerChoiceFailure.address(.insecure)) {
      try await account.choose(server: "http://desk.example.com")
    }
    #expect(account.configuration == nil)
  }

  @Test func signingOutForgetsEverythingButTheServersName() async throws {
    let account = try await stage.signedIn()
    stage.server.on("POST /api/auth/sign-out") { _ in FakeServer.Answer() }
    try await account.signOut()
    #expect(account.phase == .signedOut)
    #expect(stage.secrets.isEmpty)
    #expect(account.address == stage.server.address)
    #expect(throws: (any Error).self) {
      try account.grant(for: .random(), viewerKey: SigningKey().publicKey)
    }
  }

  @Test func signingOutWithoutAConnectionStaysSignedIn() async throws {
    let account = try await stage.signedIn()
    stage.server.isReachable = false
    await #expect(throws: ServerFailure.unreachable) { try await account.signOut() }
    #expect(account.phase == .signedIn)
  }
}
