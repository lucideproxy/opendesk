import Foundation

@testable import OpenDeskKit

@MainActor
final class FakeServer: HTTPTransport {
  struct Call {
    let host: String
    let route: String
    let headers: [String: String]
    let body: JSONValue
  }

  struct Answer {
    var status = 200
    var body = JSONValue.object([:])
    var cookie: String?
  }

  @MainActor
  final class Hold {
    fileprivate let host: String
    fileprivate let route: String
    private let arrival = AsyncStream<Void>.makeStream()
    private let departure = AsyncStream<Void>.makeStream()

    fileprivate init(host: String, route: String) {
      self.host = host
      self.route = route
    }

    func reached() async {
      for await _ in arrival.stream { return }
    }

    func release() {
      departure.continuation.yield()
    }

    fileprivate func pass() async {
      arrival.continuation.yield()
      for await _ in departure.stream { return }
    }
  }

  let address: ServerAddress
  private var holds: [Hold] = []
  private(set) var calls: [Call] = []
  private var answers: [String: (Call) throws -> Answer] = [:]
  var isReachable = true

  init(_ address: String = "https://desk.example.com") throws {
    self.address = try ServerAddress(typed: address)
    on("GET /api/config") { _ in Self.configuration(signup: true, email: false) }
    on("GET /api/auth/get-session") { call in
      call.headers["Cookie"] == nil ? Answer(body: .null) : Self.session("session-1")
    }
    on("POST /api/auth/sign-in/email") { _ in Answer(cookie: "token=first; Path=/; HttpOnly") }
    on("POST /api/devices") { _ in Answer(status: 201) }
  }

  func on(_ route: String, answer: @escaping (Call) throws -> Answer) {
    answers[route] = answer
  }

  func hold(_ route: String, at host: String = "desk.example.com") -> Hold {
    let hold = Hold(host: host, route: route)
    holds.append(hold)
    return hold
  }

  func calls(to route: String) -> [Call] {
    calls.filter { $0.route == route }
  }

  func send(_ request: URLRequest) async throws -> (Data, HTTPURLResponse) {
    guard isReachable, let url = request.url else { throw URLError(.notConnectedToInternet) }
    let body = try request.httpBody.map { try JSONDecoder().decode(JSONValue.self, from: $0) }
    let call = Call(
      host: url.host() ?? "",
      route: "\(request.httpMethod ?? "GET") \(url.path)",
      headers: request.allHTTPHeaderFields ?? [:], body: body ?? .null)
    calls.append(call)
    let answer = try answers[call.route]?(call) ?? Self.refusal(404, "not-found")
    if let index = holds.firstIndex(where: { $0.host == call.host && $0.route == call.route }) {
      await holds.remove(at: index).pass()
    }
    guard
      let response = HTTPURLResponse(
        url: url, statusCode: answer.status, httpVersion: nil,
        headerFields: answer.cookie.map { ["Set-Cookie": $0] } ?? [:])
    else { throw URLError(.badServerResponse) }
    return (try JSONEncoder().encode(answer.body), response)
  }

  static func configuration(signup: Bool, email: Bool) -> Answer {
    Answer(
      body: .object([
        "name": .string("Desk"), "routes": .array([.string("direct")]),
        "signup": .bool(signup), "email": .bool(email),
      ]))
  }

  static func session(_ id: String) -> Answer {
    Answer(
      body: .object([
        "session": .object(["id": .string(id)]),
        "user": .object(["id": .string("user-1"), "email": .string("person@example.com")]),
      ]))
  }

  static func refusal(_ status: Int, _ code: String) -> Answer {
    Answer(
      status: status,
      body: .object(["error": .object(["code": .string(code), "message": .string("no")])]))
  }

  static func machine(_ id: Identifier, key: PublicKey, name: String = "Studio") -> JSONValue {
    .object([
      "id": .string(id.text), "name": .string(name), "platform": .string("windows"),
      "hostKey": .string(key.text), "online": .bool(true), "lastSeenAt": .number(1_798_000_000_000),
    ])
  }
}

final class MemorySecrets: SecretStore, @unchecked Sendable {
  private let lock = NSLock()
  private var secrets: [String: Data] = [:]
  private var failure: SecretFailure?

  var isEmpty: Bool { lock.withLock { secrets.isEmpty } }

  func fail(with status: OSStatus?) {
    lock.withLock { failure = status.map(SecretFailure.init) }
  }

  func read(_ name: String) throws(SecretFailure) -> Data? {
    try check()
    return lock.withLock { secrets[name] }
  }

  func write(_ secret: Data, as name: String) throws(SecretFailure) {
    try check()
    lock.withLock { secrets[name] = secret }
  }

  func remove(_ name: String) throws(SecretFailure) {
    try check()
    lock.withLock { secrets[name] = nil }
  }

  private func check() throws(SecretFailure) {
    if let failure = lock.withLock({ failure }) { throw failure }
  }
}

@MainActor
final class AccountStage {
  let server: FakeServer
  let secrets = MemorySecrets()
  let preferences: UserDefaults
  private let suite = "OpenDeskKitTests.\(UUID().uuidString)"

  init(_ address: String = "https://desk.example.com") throws {
    server = try FakeServer(address)
    guard let preferences = UserDefaults(suiteName: suite) else {
      throw URLError(.cannotCreateFile)
    }
    self.preferences = preferences
  }

  isolated deinit {
    preferences.removePersistentDomain(forName: suite)
  }

  var storedPreferences: String {
    "\(preferences.persistentDomain(forName: suite) ?? [:])"
  }

  func launch() -> Account {
    let account = Account(
      secrets: secrets, transport: server, preferences: preferences,
      deviceLabel: "OpenDesk on iPhone")
    account.restore()
    return account
  }

  func signedIn() async throws -> Account {
    let account = launch()
    try await account.choose(server: server.address.origin)
    _ = try await account.signIn(email: "person@example.com", password: "a long password")
    return account
  }
}
