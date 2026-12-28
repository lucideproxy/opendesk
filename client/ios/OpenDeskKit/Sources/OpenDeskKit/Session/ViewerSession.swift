import CoreGraphics
import Foundation
import Observation

@MainActor
@Observable
public final class ViewerSession {
  static let samplesKept = 40

  public private(set) var state = SessionState.idle
  public private(set) var attemptedRoutes: [Route] = []
  public private(set) var samples: [SessionStats] = []
  public private(set) var display: DisplaySize?
  public private(set) var notice: NoticeCode?
  @ObservationIgnored public private(set) var control: RemoteControl!

  @ObservationIgnored private let host: SessionHost
  @ObservationIgnored private let environment: SessionEnvironment
  @ObservationIgnored private let provideGrant: (PublicKey) throws -> Grant
  @ObservationIgnored private var grants: GrantSource
  @ObservationIgnored private let retryTimer: OneShot
  @ObservationIgnored private var viewport: ViewportReporter!
  @ObservationIgnored private var connection: Connection?
  @ObservationIgnored private var stats: StatsMonitor?
  @ObservationIgnored private var retry = 0
  @ObservationIgnored private var hasConnected = false
  @ObservationIgnored private var isPaused = false
  @ObservationIgnored private var connectedAt: TimeInterval?

  public var settings: StreamSettings {
    didSet { if settings != oldValue { connection?.send(settings.message) } }
  }

  public var isViewOnly = false {
    didSet {
      guard isViewOnly != oldValue else { return }
      followPermission()
      if !isViewOnly, state.isConnected { viewport.startOver() }
    }
  }

  public init(
    host: SessionHost, settings: StreamSettings, environment: SessionEnvironment,
    grant: @escaping (PublicKey) throws -> Grant
  ) {
    self.host = host
    self.settings = settings
    self.environment = environment
    provideGrant = grant
    grants = GrantSource(scheduler: environment.scheduler, provide: grant)
    retryTimer = OneShot(on: environment.scheduler)
    control = RemoteControl(
      output: self, ticker: environment.ticker, scheduler: environment.scheduler)
    viewport = ViewportReporter(
      settle: environment.timing.viewportSettle, scheduler: environment.scheduler
    ) { [weak self] viewport in
      guard let self, !isViewOnly else { return }
      connection?.send(.viewport(viewport))
    }
  }

  public func start() {
    guard state == .idle || state.isClosed else { return }
    retry = 0
    hasConnected = false
    isPaused = false
    notice = nil
    grants = GrantSource(scheduler: environment.scheduler, provide: provideGrant)
    connect()
  }

  public func leave() {
    close(because: .left, telling: .viewerLeft)
  }

  public func pause() {
    guard !isPaused, state != .idle, !state.isClosed else { return }
    isPaused = true
    retryTimer.cancel()
    leaveConnection(telling: .viewerLeft)
    enter(waitingState(route: nil))
  }

  public func resume() {
    guard isPaused else { return }
    isPaused = false
    retry = 0
    connect()
  }

  public func fitMonitor(to size: CGSize) {
    viewport.change(to: size)
  }

  public func dismissNotice() {
    notice = nil
  }

  private func connect() {
    grants.discard()
    connectedAt = nil
    attemptedRoutes = []
    enter(waitingState(route: nil))
    let connection = Connection(
      host: host, grants: grants, video: settings.videoRequest(codecs: environment.codecs),
      environment: environment)
    connection.onRoute = { [weak self] in self?.follow($0) }
    connection.onConnected = { [weak self] in self?.settle(on: $0, canControl: $1) }
    connection.onEnded = { [weak self] in self?.recover(from: $0) }
    connection.onControlOpened = { [weak self] in self?.introduce() }
    connection.onControl = { [weak self] in self?.receive($0) }
    connection.onPointer = { [weak self] in self?.control.receive($0) }
    self.connection = connection
    control.startOver()
    connection.open()
  }

  private func waitingState(route: Route?) -> SessionState {
    hasConnected ? .reconnecting(route, retry: retry) : .connecting(route)
  }

  private func follow(_ route: Route) {
    attemptedRoutes.append(route)
    enter(waitingState(route: route))
  }

  private func settle(on route: Route, canControl: Bool) {
    hasConnected = true
    connectedAt = environment.scheduler.now
    enter(.connected(route, isRelayed: route.isRelay, canControl: canControl))
    stats = StatsMonitor(
      interval: environment.timing.statsInterval, scheduler: environment.scheduler,
      send: { [weak self] in self?.connection?.send($0) },
      read: { [weak self] in await self?.connection?.readReport() },
      publish: { [weak self] in self?.publish($0) })
  }

  private func introduce() {
    connection?.send(settings.message)
    viewport.startOver()
  }

  private func receive(_ message: ControlFromHost) {
    control.receive(message)
    stats?.receive(message)
    switch message {
    case .display(let size): display = size
    case .notice(let code): notice = code == .displayChanged ? notice : code
    case .pong, .stats, .cursorShape, .cursor: break
    }
  }

  private func publish(_ sample: SessionStats) {
    samples = samples.suffix(Self.samplesKept - 1) + [sample]
    if case .connected(let route, let isRelayed, let canControl) = state,
      isRelayed != sample.isRelayed
    {
      enter(.connected(route, isRelayed: sample.isRelayed, canControl: canControl))
    }
  }

  private func recover(from failure: SessionFailure) {
    leaveConnection(telling: failure.endCode)
    if let connectedAt, environment.scheduler.now - connectedAt >= environment.timing.stableAfter {
      retry = 0
    }
    let delay = environment.timing.retryDelay(retry, random: environment.random())
    guard hasConnected, !failure.isFinal, let delay else {
      close(because: .failed(failure), telling: failure.endCode)
      return
    }
    retry += 1
    enter(waitingState(route: nil))
    retryTimer.start(after: delay) { [weak self] in self?.connect() }
  }

  private func close(because reason: CloseReason, telling code: EndCode) {
    guard !state.isClosed else { return }
    retryTimer.cancel()
    viewport.stop()
    leaveConnection(telling: code)
    enter(.closed(reason))
  }

  private func leaveConnection(telling code: EndCode) {
    control.isEnabled = false
    stats?.stop()
    stats = nil
    samples = []
    connection?.end(code)
    connection = nil
  }

  private func enter(_ next: SessionState) {
    guard state != next else { return }
    state = next
    followPermission()
  }

  private func followPermission() {
    if case .connected(_, _, let canControl) = state {
      control.isEnabled = canControl && !isViewOnly
    } else {
      control.isEnabled = false
    }
  }
}

extension ViewerSession: RemoteInput {
  public func send(_ message: ControlToHost) {
    connection?.send(message)
  }

  public func send(_ packet: PointerPacket) {
    connection?.send(packet)
  }
}
