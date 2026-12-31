import Foundation
import Observation
import os

@MainActor
@Observable
public final class Account {
  public enum Phase: Equatable, Sendable {
    case locked, signedOut, signedIn
  }

  public enum SignInOutcome: Equatable, Sendable {
    case signedIn, needsConfirmation
  }

  public enum SignInFailure: Error, Equatable, Sendable {
    case server(ServerFailure)
    case signupClosed
    case storage
    case superseded
  }

  public enum ServerChoiceFailure: Error, Equatable, Sendable {
    case address(ServerAddress.Problem)
    case server(ServerFailure)
    case superseded
  }

  private static let addressKey = "server"
  private static let installedKey = "installed"
  private static let unverifiedEmail = "EMAIL_NOT_VERIFIED"

  public private(set) var phase = Phase.locked
  public private(set) var address: ServerAddress?
  public private(set) var configuration: ServerConfiguration?
  public private(set) var login: Login?
  public private(set) var hasSessionEnded = false

  @ObservationIgnored private let vault: AccountVault
  @ObservationIgnored private let transport: any HTTPTransport
  @ObservationIgnored private let preferences: UserDefaults
  @ObservationIgnored private let deviceLabel: String
  @ObservationIgnored private let clock: () -> Date
  @ObservationIgnored private let log = Logger(subsystem: "OpenDesk", category: "account")
  @ObservationIgnored private var client: ServerClient?
  @ObservationIgnored private var saved: SavedAccount?
  @ObservationIgnored private var registration: Registration?
  @ObservationIgnored private var latestAttempt = 0

  private struct Registration {
    let sessionId: String
    let task: Task<Result<Void, ServerFailure>, Never>
  }

  public init(
    secrets: any SecretStore, transport: any HTTPTransport, preferences: UserDefaults,
    deviceLabel: String, defaultServer: String? = nil, clock: @escaping () -> Date = Date.init
  ) {
    vault = AccountVault(secrets: secrets)
    self.transport = transport
    self.preferences = preferences
    self.deviceLabel = deviceLabel
    self.clock = clock
    let known = preferences.string(forKey: Self.addressKey) ?? defaultServer
    address = known.flatMap { try? ServerAddress(typed: $0) }
  }

  public func restore() {
    guard phase == .locked else { return }
    do {
      if !preferences.bool(forKey: Self.installedKey) {
        try vault.clear()
        preferences.set(true, forKey: Self.installedKey)
      }
      guard let saved = try vault.load() else {
        phase = .signedOut
        return
      }
      open(saved)
    } catch {
      log.error("reading the saved sign-in failed: \(error.status)")
      if !error.isLocked { phase = .signedOut }
    }
  }

  public func choose(server typed: String) async throws(ServerChoiceFailure) {
    let address: ServerAddress
    do {
      address = try ServerAddress(typed: typed)
    } catch {
      throw .address(error)
    }
    let attempt = startAttempt()
    let client = ServerClient(address: address, transport: transport, clock: clock)
    let found: ServerConfiguration
    do {
      found = try await client.configuration()
    } catch {
      throw attempt == latestAttempt ? .server(error) : .superseded
    }
    guard attempt == latestAttempt else { throw .superseded }
    configuration = found
    self.client = client
    self.address = address
    preferences.set(address.origin, forKey: Self.addressKey)
  }

  public func leaveServer() {
    guard phase == .signedOut else { return }
    _ = startAttempt()
    client = nil
    configuration = nil
  }

  public func signIn(email: String, password: String) async throws(SignInFailure) -> SignInOutcome {
    let client = try clientForSigningIn()
    let attempt = startAttempt()
    let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
    do {
      try await answer(to: attempt) { () async throws(ServerFailure) in
        try await client.signIn(email: email, password: password)
      }
    } catch {
      guard case .server(let failure) = error, failure.code == Self.unverifiedEmail
      else { throw error }
      try await answer(to: attempt) { () async throws(ServerFailure) in
        try await client.sendConfirmation(email: email)
      }
      return .needsConfirmation
    }
    try await finishSigningIn(with: client, for: attempt)
    return .signedIn
  }

  public func createAccount(name: String, email: String, password: String)
    async throws(SignInFailure) -> SignInOutcome
  {
    let client = try clientForSigningIn()
    let attempt = startAttempt()
    let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
    do {
      try await answer(to: attempt) { () async throws(ServerFailure) in
        try await client.signUp(name: name, email: email, password: password)
      }
    } catch {
      guard error != .superseded else { throw error }
      try await reloadConfiguration(from: client, for: attempt)
      throw configuration?.isSignupOpen == false ? .signupClosed : error
    }
    try await reloadConfiguration(from: client, for: attempt)
    guard configuration?.sendsEmail != true else { return .needsConfirmation }
    try await finishSigningIn(with: client, for: attempt)
    return .signedIn
  }

  public func resendConfirmation(to email: String) async throws(SignInFailure) {
    let client = try clientForSigningIn()
    let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
    do {
      try await client.sendConfirmation(email: email)
    } catch {
      throw .server(error)
    }
  }

  public func requestPasswordReset(for email: String) async throws(SignInFailure) {
    let client = try clientForSigningIn()
    let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
    do {
      try await client.requestPasswordReset(email: email)
    } catch {
      throw .server(error)
    }
  }

  public func signOut() async throws(ServerFailure) {
    do {
      try await perform { client throws(ServerFailure) in try await client.signOut() }
    } catch {
      guard error.reason == .unauthorized else { throw error }
    }
    forget()
  }

  public func changePassword(from current: String, to new: String) async throws(ServerFailure) {
    try await perform { client throws(ServerFailure) in
      try await client.changePassword(from: current, to: new)
    }
    await confirmSession()
    try? await register()
  }

  public func confirmSession() async {
    guard let client, saved != nil else { return }
    do {
      let current = try await client.currentLogin()
      guard client === self.client else { return }
      if let current {
        keep(current)
      } else {
        forget()
        hasSessionEnded = true
      }
    } catch {
      log.info("the session could not be confirmed")
    }
  }

  public func loadConfiguration() async {
    guard configuration == nil, let client else { return }
    let found = try? await client.configuration()
    guard client === self.client, configuration == nil else { return }
    configuration = found
  }

  public var deviceKey: PublicKey? { signingKey?.publicKey }

  public func register() async throws(ServerFailure) {
    guard let login, let signingKey, let client else { throw .signedOut }
    if registration?.sessionId != login.sessionId {
      let (label, now) = (deviceLabel, clock())
      let task = Task { () async -> Result<Void, ServerFailure> in
        guard
          let proof = try? TokenSigner(key: signingKey).keyProof(for: client.address, at: now)
        else { return .failure(.unreadable) }
        do throws(ServerFailure) {
          try await client.register(proof: proof, label: label)
          return .success(())
        } catch {
          return .failure(error)
        }
      }
      registration = Registration(sessionId: login.sessionId, task: task)
    }
    guard let current = registration else { return }
    do {
      try await current.task.value.get()
    } catch {
      if registration?.sessionId == current.sessionId { registration = nil }
      if error.reason == .unauthorized { await confirmSession() }
      throw error
    }
  }

  public func sessionHost(for machine: Machine) -> SessionHost? {
    guard let saved else { return nil }
    let key = saved.hostKeys[machine.id.text] ?? machine.hostKey
    trust(key, for: machine.id)
    return SessionHost(server: saved.server, machineId: machine.id, key: key)
  }

  public func grant(for machineId: Identifier, viewerKey: PublicKey) throws -> Grant {
    guard let signingKey, let login else { throw ServerFailure.signedOut }
    return try TokenSigner(key: signingKey).grant(
      GrantRequest(
        machineId: machineId, viewerKey: viewerKey, permissions: [.view, .control]),
      userId: login.userId, at: clock())
  }

  public func lookUp(_ code: PairingCode) async throws(PairingFailure) -> PairingPreview {
    guard let client else { throw .server(.signedOut) }
    do {
      return try await client.lookUp(code)
    } catch {
      if case .server(let failure) = error, failure.reason == .unauthorized {
        await confirmSession()
      }
      throw error
    }
  }

  public func pair(_ preview: PairingPreview) async throws(PairingFailure) {
    do {
      try await register()
    } catch {
      throw .server(error)
    }
    guard let client, let deviceKey else { throw .server(.signedOut) }
    do {
      try await client.claim(preview, for: deviceKey)
    } catch {
      guard error == .alreadyUsed, try await isPaired(with: preview.host) else { throw error }
    }
    trust(preview.host.hostKey, for: preview.host.machineId)
  }

  private func isPaired(with host: PairedHost) async throws(PairingFailure) -> Bool {
    do {
      let machines = try await perform { client throws(ServerFailure) in
        try await client.machines()
      }
      return machines.contains { $0.id == host.machineId && $0.hostKey == host.hostKey }
    } catch {
      throw .server(error)
    }
  }

  func perform<Value>(
    _ work: @MainActor (ServerClient) async throws(ServerFailure) -> Value
  ) async throws(ServerFailure) -> Value {
    guard let client else { throw .signedOut }
    do {
      return try await work(client)
    } catch {
      if error.reason == .unauthorized { await confirmSession() }
      throw error
    }
  }

  private var signingKey: SigningKey? {
    saved.flatMap { SigningKey(seed: $0.deviceSeed) }
  }

  private func clientForSigningIn() throws(SignInFailure) -> ServerClient {
    guard let client, phase == .signedOut else { throw .server(.unreachable) }
    return ServerClient(address: client.address, transport: transport, clock: clock)
  }

  private func startAttempt() -> Int {
    latestAttempt += 1
    return latestAttempt
  }

  private func answer<Value>(
    to attempt: Int, _ work: @MainActor () async throws(ServerFailure) -> Value
  ) async throws(SignInFailure) -> Value {
    let value: Value
    do {
      value = try await work()
    } catch {
      throw attempt == latestAttempt ? .server(error) : .superseded
    }
    guard attempt == latestAttempt else { throw .superseded }
    return value
  }

  private func reloadConfiguration(from client: ServerClient, for attempt: Int)
    async throws(SignInFailure)
  {
    let found = try? await client.configuration()
    guard attempt == latestAttempt else { throw .superseded }
    configuration = found ?? configuration
  }

  private func finishSigningIn(with client: ServerClient, for attempt: Int)
    async throws(SignInFailure)
  {
    let login = try await answer(to: attempt) { () async throws(ServerFailure) in
      try await client.currentLogin()
    }
    guard let login else { throw .server(.unreadable) }
    let account = SavedAccount(
      server: client.address, cookies: client.cookies, login: login, deviceSeed: SigningKey().seed)
    do {
      try vault.save(account)
    } catch {
      log.error("saving the sign-in failed: \(error.status)")
      throw .storage
    }
    open(account)
  }

  private func open(_ account: SavedAccount) {
    let client = ServerClient(
      address: account.server, cookies: account.cookies, transport: transport, clock: clock)
    client.onCookiesChange = { [weak self] cookies in
      self?.update { $0.cookies = cookies }
    }
    self.client = client
    saved = account
    address = account.server
    login = account.login
    hasSessionEnded = false
    phase = .signedIn
  }

  private func keep(_ current: Login) {
    guard current != login else { return }
    login = current
    update { $0.login = current }
  }

  private func trust(_ key: PublicKey, for machineId: Identifier) {
    update { $0.hostKeys[machineId.text] = key }
  }

  private func update(_ change: (inout SavedAccount) -> Void) {
    guard var account = saved else { return }
    change(&account)
    guard account != saved else { return }
    saved = account
    do {
      try vault.save(account)
    } catch {
      log.error("updating the saved sign-in failed: \(error.status)")
    }
  }

  private func forget() {
    client?.onCookiesChange = { _ in }
    client = client.map {
      ServerClient(address: $0.address, transport: transport, clock: clock)
    }
    saved = nil
    login = nil
    registration = nil
    phase = .signedOut
    do {
      try vault.clear()
    } catch {
      log.error("removing the saved sign-in failed: \(error.status)")
    }
  }
}

extension ServerFailure {
  static let signedOut = ServerFailure.refused(.unauthorized, code: nil, message: nil)
}
