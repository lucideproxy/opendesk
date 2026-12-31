import CoreGraphics
import Foundation

@testable import OpenDeskKit

@MainActor
final class FakeSocket: SignalingSocket {
  let url: URL
  let grant: String
  var onEvent: (SocketEvent) -> Void = { _ in }
  private(set) var sent: [JSONValue] = []
  private(set) var pings = 0
  private(set) var isClosed = false

  init(url: URL, grant: String) {
    self.url = url
    self.grant = grant
  }

  func send(_ text: String) {
    if text == "ping" {
      pings += 1
    } else if let json = try? JSONValue(text: text) {
      sent.append(json)
    }
  }

  func close() {
    isClosed = true
  }

  func deliver(_ fields: [String: JSONValue]) throws {
    onEvent(.text(try JSONValue.object(fields).text))
  }

  func sent(_ type: String) -> [JSONValue] {
    sent.filter { $0.string("type") == type }
  }
}

@MainActor
final class FakePeer: PeerTransport {
  struct Unusable: Error {}

  let configuration: PeerConfiguration
  var onEvent: (PeerEvent) -> Void = { _ in }
  var report: StreamReport?
  var acceptsOffers = true
  private(set) var offers: [String] = []
  private(set) var applied: [String] = []
  private(set) var candidates: [IceCandidate?] = []
  private(set) var control: [JSONValue] = []
  private(set) var pointer: [Data] = []
  private(set) var isClosed = false

  init(configuration: PeerConfiguration) {
    self.configuration = configuration
  }

  func answer(offer: String) async throws -> String {
    guard acceptsOffers else { throw Unusable() }
    offers.append(offer)
    return "v=0\r\na=viewer \(offers.count)\r\n"
  }

  func apply(answer: String) async throws {
    applied.append(answer)
  }

  func add(_ candidate: IceCandidate?) async throws {
    candidates.append(candidate)
  }

  func sendControl(_ text: String) {
    if let json = try? JSONValue(text: text) { control.append(json) }
  }

  func sendPointer(_ data: Data) {
    pointer.append(data)
  }

  func readReport() async -> StreamReport? {
    report
  }

  func close() {
    isClosed = true
  }

  func control(_ type: String) -> [JSONValue] {
    control.filter { $0.string("type") == type }
  }
}

@MainActor
final class FakeRoutes: RouteMemory {
  var remembered: [Identifier: Route] = [:]
  private(set) var writes = 0

  func recall(for machineId: Identifier, at now: Date) -> Route? {
    remembered[machineId]
  }

  func remember(_ route: Route, for machineId: Identifier, at now: Date) {
    writes += 1
    remembered[machineId] = route
  }
}

@MainActor
final class SessionStage {
  static let offerSDP = "v=0\r\na=host\r\n"

  let scheduler = ManualScheduler()
  let routes = FakeRoutes()
  let hostKey = SigningKey()
  let deviceKey = SigningKey()
  let machineId = Identifier.random()
  let hostChallenge = Challenge.random()
  private(set) var sockets: [FakeSocket] = []
  private(set) var peers: [FakePeer] = []
  private(set) var grants = 0
  private(set) var viewerKeys: [PublicKey] = []
  private(set) var session: ViewerSession!
  private(set) var states: [SessionState] = []

  init(random: Double = 0.5) throws {
    let server = try ServerAddress(typed: "https://desk.example.com")
    var environment = SessionEnvironment(
      openSocket: { [weak self] url, grant in
        let socket = FakeSocket(url: url, grant: grant)
        self?.sockets.append(socket)
        return socket
      },
      makeTransport: { [weak self] configuration in
        let peer = FakePeer(configuration: configuration)
        self?.peers.append(peer)
        return peer
      },
      codecs: [.h264High, .h264Baseline], routes: routes, scheduler: scheduler,
      ticker: ManualTicker())
    environment.random = { random }
    session = ViewerSession(
      host: SessionHost(server: server, machineId: machineId, key: hostKey.publicKey),
      settings: StreamSettings(), environment: environment
    ) { [unowned self] viewerKey in
      grants += 1
      viewerKeys.append(viewerKey)
      return try TokenSigner(key: deviceKey).grant(
        GrantRequest(
          machineId: machineId, viewerKey: viewerKey, permissions: [.view, .control]),
        userId: "user-1", at: scheduler.date)
    }
  }

  var socket: FakeSocket { sockets[sockets.count - 1] }
  var peer: FakePeer { peers[peers.count - 1] }
  var request: JSONValue { socket.sent("session.request").last ?? .null }

  func settle() async {
    for _ in 0..<30 { await Task.yield() }
  }

  func ready(_ routes: [String] = ["direct", "cloudflare"], hostOnline: Bool = true) throws {
    try socket.deliver([
      "type": .string("server.ready"), "role": .string("viewer"),
      "machineId": .string(machineId.text), "hostOnline": .bool(hostOnline),
      "routes": .array(routes.map { .string($0) }), "routeTimeoutMs": .number(4000),
    ])
  }

  func reply(_ type: String, _ fields: [String: JSONValue] = [:]) throws {
    let addressed: [String: JSONValue] = [
      "type": .string(type), "sessionId": request["sessionId"] ?? .null,
      "attempt": request["attempt"] ?? .null,
    ]
    try socket.deliver(addressed.merging(fields) { _, new in new })
  }

  func ice(relayOnly: Bool = false) throws {
    try reply(
      "session.ice",
      [
        "route": request["route"] ?? .null, "relayOnly": .bool(relayOnly),
        "iceServers": .array([.object(["urls": .array([.string("stun:127.0.0.1:9")])])]),
      ])
  }

  func offer(signedBy key: SigningKey? = nil, sdp: String? = nil, challenge: Challenge? = nil)
    throws
  {
    guard let session = request.string("sessionId").flatMap(Identifier.init),
      let attempt = request.integer("attempt"),
      let asked = request.string("challenge").flatMap(Challenge.init)
    else { throw InvalidMessage("nothing was requested") }
    let signed = SignedDescription(
      kind: .offer, machineId: machineId, sessionId: session, attempt: attempt,
      challenge: challenge ?? asked, sdp: Self.offerSDP)
    try reply(
      "session.offer",
      [
        "sdp": .string(sdp ?? Self.offerSDP), "challenge": .string(hostChallenge.text),
        "signature": .string(try signed.signature(by: key ?? hostKey).text),
      ])
  }

  func connect() async throws {
    if session.state == .idle { session.start() }
    try ready()
    try ice()
    try offer()
    await settle()
    peer.onEvent(.state(.connected))
    peer.onEvent(.controlOpened)
    await settle()
  }
}
