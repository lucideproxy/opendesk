import CoreVideo
import Foundation
import OpenDeskRTC
import Testing

@testable import OpenDeskKit

struct LiveSettings {
  let server: String
  let pairingCode: String
  let inputLog: URL

  static let current: LiveSettings? = {
    let environment = ProcessInfo.processInfo.environment
    guard let server = environment["OPENDESK_LIVE_SERVER"],
      let code = environment["OPENDESK_LIVE_CODE"],
      let log = environment["OPENDESK_LIVE_INPUT_LOG"]
    else { return nil }
    return LiveSettings(server: server, pairingCode: code, inputLog: URL(filePath: log))
  }()
}

struct LiveTimeout: Error {
  let waitingFor: String
}

final class ProcessSecrets: SecretStore, @unchecked Sendable {
  private let lock = NSLock()
  private var secrets: [String: Data] = [:]

  func read(_ name: String) throws(SecretFailure) -> Data? {
    lock.withLock { secrets[name] }
  }

  func write(_ secret: Data, as name: String) throws(SecretFailure) {
    lock.withLock { secrets[name] = secret }
  }

  func remove(_ name: String) throws(SecretFailure) {
    lock.withLock { secrets[name] = nil }
  }
}

final class PictureLog: PictureSink, @unchecked Sendable {
  struct Seen {
    let frame: UInt32
    let ageMs: Double
    let width: Int
    let height: Int
  }

  private let lock = NSLock()
  private var pictures: [Seen] = []
  private var unread = 0

  var seen: [Seen] { lock.withLock { pictures } }
  var unreadable: Int { lock.withLock { unread } }

  func forget() {
    lock.withLock { pictures.removeAll() }
  }

  func show(_ picture: VideoPicture) {
    let code = TimingCode(picture.pixels)
    lock.withLock {
      guard let code else {
        unread += 1
        return
      }
      pictures.append(
        Seen(
          frame: code.frame, ageMs: code.age(at: Date()),
          width: CVPixelBufferGetWidth(picture.pixels),
          height: CVPixelBufferGetHeight(picture.pixels)))
    }
  }
}

@MainActor
final class NoTicker: FrameTicker {
  func start(_ onFrame: @escaping @MainActor (TimeInterval) -> Void) {}
  func stop() {}
}

@MainActor
final class LiveStage {
  let settings: LiveSettings
  let account: Account
  let machines: MachineList
  let pictures = PictureLog()
  private let suite = "OpenDeskLiveTests.\(UUID().uuidString)"

  init(_ settings: LiveSettings) throws {
    self.settings = settings
    let preferences = try #require(UserDefaults(suiteName: suite))
    account = Account(
      secrets: ProcessSecrets(), transport: PrivateHTTP(), preferences: preferences,
      deviceLabel: "OpenDesk live test")
    machines = MachineList(account: account)
    account.restore()
  }

  func forget() {
    UserDefaults().removePersistentDomain(forName: suite)
  }

  func signUpAndPair() async throws -> Machine {
    try await account.choose(server: settings.server)
    let outcome = try await account.createAccount(
      name: "Live test", email: "live-\(UUID().uuidString.prefix(8))@example.com",
      password: UUID().uuidString)
    #expect(outcome == .signedIn)
    let code = try #require(PairingCode(typed: settings.pairingCode))
    let preview = try await account.lookUp(code)
    try await account.pair(preview)
    return try await until("the machine to come online") {
      await self.machines.refresh()
      return self.machines.machines?.first { $0.id == preview.host.machineId && $0.isOnline }
    }
  }

  func session(for machine: Machine) throws -> ViewerSession {
    let environment = SessionEnvironment(
      openSocket: { WebSocketSignaling(url: $0, grant: $1) },
      makeTransport: { [pictures] in WebRTCEngine.shared.makePeer($0, showing: pictures) },
      codecs: WebRTCEngine.shared.codecs, routes: SavedRoutes(), scheduler: SystemScheduler(),
      ticker: NoTicker())
    return ViewerSession(
      host: try #require(account.sessionHost(for: machine)), settings: StreamSettings(),
      environment: environment
    ) { [account] in try account.grant(for: machine.id, viewerKey: $0) }
  }

  func events() throws -> [[String: Any]] {
    let text = try String(contentsOf: settings.inputLog, encoding: .utf8)
    return try text.split(separator: "\n").compactMap {
      try JSONSerialization.jsonObject(with: Data($0.utf8)) as? [String: Any]
    }
  }

  func until<Value>(
    _ what: String, within seconds: Double = 15, _ check: @MainActor () async throws -> Value?
  ) async throws -> Value {
    let end = Date().addingTimeInterval(seconds)
    while Date() < end {
      if let value = try await check() { return value }
      try await Task.sleep(for: .milliseconds(50))
    }
    throw LiveTimeout(waitingFor: what)
  }

  func until(
    _ what: String, within seconds: Double = 15, _ check: @MainActor () async throws -> Bool
  ) async throws {
    let _: Bool = try await until(what, within: seconds) { try await check() ? true : nil }
  }
}
