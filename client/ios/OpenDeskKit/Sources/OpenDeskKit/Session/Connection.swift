import Foundation

public struct SessionHost: Equatable, Sendable {
  public let server: ServerAddress
  public let machineId: Identifier
  public let key: PublicKey

  public init(server: ServerAddress, machineId: Identifier, key: PublicKey) {
    self.server = server
    self.machineId = machineId
    self.key = key
  }
}

@MainActor
public struct SessionEnvironment {
  public var openSocket: (URL, _ grant: String) -> any SignalingSocket
  public var makeTransport: (PeerConfiguration) -> any PeerTransport
  public var codecs: [VideoCodec]
  public var routes: any RouteMemory
  public var scheduler: any Scheduler
  public var ticker: any FrameTicker
  public var timing = SessionTiming()
  public var random: () -> Double = { .random(in: 0..<1) }

  public init(
    openSocket: @escaping (URL, _ grant: String) -> any SignalingSocket,
    makeTransport: @escaping (PeerConfiguration) -> any PeerTransport, codecs: [VideoCodec],
    routes: any RouteMemory, scheduler: any Scheduler, ticker: any FrameTicker
  ) {
    self.openSocket = openSocket
    self.makeTransport = makeTransport
    self.codecs = codecs
    self.routes = routes
    self.scheduler = scheduler
    self.ticker = ticker
  }
}

@MainActor
final class GrantSource {
  let sessionKey = SigningKey()
  private let provide: (PublicKey) throws -> Grant
  private let scheduler: any Scheduler
  private var current: Grant?

  init(scheduler: any Scheduler, provide: @escaping (PublicKey) throws -> Grant) {
    self.scheduler = scheduler
    self.provide = provide
  }

  func grant() throws(SessionFailure) -> Grant {
    if let current, scheduler.date < current.renewAt { return current }
    do {
      let grant = try provide(sessionKey.publicKey)
      current = grant
      return grant
    } catch {
      throw .grantFailed
    }
  }

  func discard() {
    current = nil
  }
}

@MainActor
final class Connection {
  var onRoute: (Route) -> Void = { _ in }
  var onConnected: (_ route: Route, _ canControl: Bool) -> Void = { _, _ in }
  var onEnded: (SessionFailure) -> Void = { _ in }
  var onControlOpened: () -> Void = {}
  var onControl: (ControlFromHost) -> Void = { _ in }
  var onPointer: (PointerPacket) -> Void = { _ in }

  private let host: SessionHost
  private let grants: GrantSource
  private let video: VideoRequest
  private let environment: SessionEnvironment
  private let identity: SessionIdentity
  private var signaling: Signaling?
  private var current: PeerAttempt?
  private var attempt = 0
  private var untried: [Route] = []
  private var tried: [TriedRoute] = []
  private var routeTimeout: TimeInterval = 0
  private var remembered: Route?
  private var isOver = false

  init(
    host: SessionHost, grants: GrantSource, video: VideoRequest, environment: SessionEnvironment
  ) {
    self.host = host
    self.grants = grants
    self.video = video
    self.environment = environment
    identity = SessionIdentity(
      machineId: host.machineId, hostKey: host.key, sessionId: .random(),
      sessionKey: grants.sessionKey)
  }

  func open() {
    do throws(SessionFailure) {
      let grant = try grants.grant()
      let socket = environment.openSocket(
        host.server.signalingURL(for: host.machineId), grant.token)
      let signaling = Signaling(
        socket: socket, timing: environment.timing, scheduler: environment.scheduler)
      signaling.onReady = { [weak self] in self?.begin($0) }
      signaling.onMessage = { [weak self] in self?.receive($0) }
      signaling.onClose = { [weak self] in self?.loseSignaling($0) }
      self.signaling = signaling
    } catch {
      fail(error)
    }
  }

  func end(_ code: EndCode) {
    guard !isOver else { return }
    isOver = true
    sendEnd(code)
    tearDown()
  }

  func send(_ message: ControlToHost) {
    current?.send(message)
  }

  func send(_ packet: PointerPacket) {
    current?.send(packet)
  }

  func readReport() async -> StreamReport? {
    await current?.readReport()
  }

  private func begin(_ ready: ServerReady) {
    guard ready.hostOnline else {
      fail(.hostOffline)
      return
    }
    remembered = environment.routes.recall(for: host.machineId, at: environment.scheduler.date)
    untried = orderRoutes(ready.routes, startingWith: remembered)
    routeTimeout = TimeInterval(ready.routeTimeoutMs) / 1000
    tryNextRoute()
  }

  private func tryNextRoute() {
    guard !untried.isEmpty else {
      fail(.routesFailed(tried))
      return
    }
    let route = untried.removeFirst()
    onRoute(route)
    do throws(SessionFailure) {
      let grant = try grants.grant()
      attempt += 1
      start(route, with: grant)
    } catch {
      fail(error)
    }
  }

  private func start(_ route: Route, with grant: Grant) {
    let peer = PeerAttempt(
      identity: identity,
      request: PeerAttempt.Request(
        attempt: attempt, route: route, grant: grant.token, video: video, timeout: routeTimeout),
      timing: environment.timing, scheduler: environment.scheduler,
      send: { [weak self] in self?.signaling?.send($0) },
      makeTransport: environment.makeTransport)
    peer.onConnected = { [weak self] in self?.settle(on: route, canControl: grant.canControl) }
    peer.onEnded = { [weak self] in self?.leave(route, because: $0) }
    peer.onControlOpened = { [weak self] in self?.onControlOpened() }
    peer.onControl = { [weak self] in self?.onControl($0) }
    peer.onPointer = { [weak self] in self?.onPointer($0) }
    current = peer
    peer.start()
  }

  private func settle(on route: Route, canControl: Bool) {
    if route != remembered {
      environment.routes.remember(
        route, for: host.machineId, at: environment.scheduler.date)
    }
    onConnected(route, canControl)
  }

  private func leave(_ route: Route, because failure: AttemptFailure) {
    guard !isOver else { return }
    current = nil
    switch failure {
    case .route(let reason):
      tried.append(TriedRoute(route: route, reason: reason))
      tryNextRoute()
    case .session(let failure):
      fail(failure)
    }
  }

  private func receive(_ message: ServerMessage) {
    if case .end(let ending) = message, ending.code == .accessRemoved,
      ending.sessionId == identity.sessionId
    {
      signaling?.close(because: .accessRemoved)
      return
    }
    current?.receive(message)
  }

  private func loseSignaling(_ failure: SessionFailure) {
    guard !isOver else { return }
    if let current { current.loseSignaling(failure) } else { fail(failure) }
  }

  private func fail(_ failure: SessionFailure) {
    guard !isOver else { return }
    isOver = true
    sendEnd(failure.endCode)
    tearDown()
    onEnded(failure)
  }

  private func sendEnd(_ code: EndCode) {
    guard attempt > 0 else { return }
    signaling?.send(
      .end(SessionEnd(sessionId: identity.sessionId, attempt: attempt, code: code)))
  }

  private func tearDown() {
    current?.dispose()
    current = nil
    signaling?.close()
  }
}
