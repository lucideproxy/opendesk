import Foundation

enum AttemptFailure: Error, Equatable {
  case route(RouteFailure)
  case session(SessionFailure)
}

struct SessionIdentity {
  let machineId: Identifier
  let hostKey: PublicKey
  let sessionId: Identifier
  let sessionKey: SigningKey
}

@MainActor
final class PeerAttempt {
  struct Request {
    let attempt: Int
    let route: Route
    let grant: String
    let video: VideoRequest
    let timeout: TimeInterval
  }

  var onConnected: () -> Void = {}
  var onEnded: (AttemptFailure) -> Void = { _ in }
  var onControlOpened: () -> Void = {}
  var onControl: (ControlFromHost) -> Void = { _ in }
  var onPointer: (PointerPacket) -> Void = { _ in }

  private let identity: SessionIdentity
  private let request: Request
  private let send: (ViewerMessage) -> Void
  private let makeTransport: (PeerConfiguration) -> any PeerTransport
  private let timing: SessionTiming
  private let routeTimer: OneShot
  private let dropTimer: OneShot
  private let challenge = Challenge.random()
  private var transport: (any PeerTransport)?
  private var offer: SessionOffer?
  private var remoteCandidates: [IceCandidate?] = []
  private var localCandidates: [IceCandidate?] = []
  private var acceptsRemoteCandidates = false
  private var hasAnswered = false
  private(set) var isConnected = false
  private(set) var isOver = false

  init(
    identity: SessionIdentity, request: Request, timing: SessionTiming, scheduler: any Scheduler,
    send: @escaping (ViewerMessage) -> Void,
    makeTransport: @escaping (PeerConfiguration) -> any PeerTransport
  ) {
    self.identity = identity
    self.request = request
    self.timing = timing
    self.send = send
    self.makeTransport = makeTransport
    routeTimer = OneShot(on: scheduler)
    dropTimer = OneShot(on: scheduler)
  }

  func start() {
    routeTimer.start(after: request.timeout) { [weak self] in self?.end(.route(.timeout)) }
    send(
      .request(
        SessionRequest(
          sessionId: identity.sessionId, attempt: request.attempt, route: request.route,
          grant: request.grant, challenge: challenge, video: request.video)))
  }

  func dispose() {
    end(.session(.connectionLost))
  }

  func send(_ message: ControlToHost) {
    guard !isOver, let text = try? message.encoded() else { return }
    transport?.sendControl(text)
  }

  func send(_ packet: PointerPacket) {
    guard !isOver else { return }
    transport?.sendPointer(packet.encoded)
  }

  func readReport() async -> StreamReport? {
    guard !isOver, let transport else { return nil }
    return await transport.readReport()
  }

  func receive(_ message: ServerMessage) {
    guard !isOver, isAddressedHere(message) else { return }
    switch message {
    case .ice(let ice): create(ice)
    case .offer(let offer): take(offer)
    case .candidate(let shared): addRemote(shared.candidate)
    case .reject(let reject): end(.session(SessionFailure(reject.code)))
    case .end(let ending): follow(ending.code)
    case .problem(let problem): follow(problem.code)
    case .presence(let presence): if !presence.hostOnline { loseHost() }
    case .ready: break
    }
  }

  func loseSignaling(_ failure: SessionFailure) {
    end(.session(isConnected && failure == .serverUnreachable ? .connectionLost : failure))
  }

  private func isAddressedHere(_ message: ServerMessage) -> Bool {
    func matches(_ sessionId: Identifier, _ attempt: Int) -> Bool {
      sessionId == identity.sessionId && attempt == request.attempt
    }
    return switch message {
    case .ice(let ice): matches(ice.sessionId, ice.attempt)
    case .offer(let offer): matches(offer.sessionId, offer.attempt)
    case .candidate(let shared): matches(shared.sessionId, shared.attempt)
    case .reject(let reject): matches(reject.sessionId, reject.attempt)
    case .end(let ending): matches(ending.sessionId, ending.attempt)
    case .problem(let problem):
      matches(problem.sessionId ?? identity.sessionId, problem.attempt ?? request.attempt)
    case .ready, .presence: true
    }
  }

  private func end(_ failure: AttemptFailure) {
    guard !isOver else { return }
    isOver = true
    routeTimer.cancel()
    dropTimer.cancel()
    transport?.onEvent = { _ in }
    transport?.close()
    onEnded(failure)
  }

  private func lose() {
    end(isConnected ? .session(.connectionLost) : .route(.connectionFailed))
  }

  private func loseHost() {
    if !isConnected { end(.session(.hostOffline)) }
  }

  private func expectDrop(within grace: TimeInterval) {
    guard !dropTimer.isPending else { return }
    dropTimer.start(after: grace) { [weak self] in self?.lose() }
  }

  private func follow(_ code: EndCode) {
    switch code {
    case .replaced: end(.session(.replaced))
    case .hostStopped: end(.session(.hostStopped))
    case .tampered: end(.session(.tampered))
    case .hostDisconnected: loseHost()
    case .internal, .viewerLeft: end(.session(.connectionLost))
    case .routeFailed: lose()
    case .accessRemoved: break
    }
  }

  private func follow(_ code: ServerProblemCode) {
    guard !isConnected else { return }
    switch code {
    case .routeUnavailable: end(.route(.routeUnavailable))
    case .relayLimit: end(.route(.relayLimit))
    case .hostOffline: loseHost()
    case .rateLimited: end(.session(.rateLimited))
    case .badMessage, .internal: end(.session(.serverError))
    }
  }

  private func create(_ ice: SessionICE) {
    guard transport == nil else { return }
    let created = makeTransport(
      PeerConfiguration(
        iceServers: ice.iceServers, relayOnly: ice.relayOnly || request.route.isRelay))
    created.onEvent = { [weak self] in self?.receive($0) }
    transport = created
    answerWhenReady()
  }

  private func take(_ offer: SessionOffer) {
    guard self.offer == nil else { return }
    self.offer = offer
    let description = describe(.offer, challenge: challenge, sdp: offer.sdp)
    guard description.isSigned(by: identity.hostKey, with: offer.signature) else {
      end(.session(.tampered))
      return
    }
    answerWhenReady()
  }

  private func answerWhenReady() {
    guard let transport, let offer else { return }
    Task {
      do {
        try await answer(offer, over: transport)
      } catch {
        end(.route(.connectionFailed))
      }
    }
  }

  private func answer(_ offer: SessionOffer, over transport: any PeerTransport) async throws {
    let sdp = try await transport.answer(offer: offer.sdp)
    guard !isOver else { return }
    acceptsRemoteCandidates = true
    let early = remoteCandidates
    remoteCandidates.removeAll()
    for candidate in early { addRemote(candidate) }
    let signature = try describe(.answer, challenge: offer.challenge, sdp: sdp)
      .signature(by: identity.sessionKey)
    try await transport.apply(answer: sdp)
    guard !isOver else { return }
    send(
      .answer(
        SessionAnswer(
          sessionId: identity.sessionId, attempt: request.attempt, sdp: sdp,
          signature: signature)))
    hasAnswered = true
    let gathered = localCandidates
    localCandidates.removeAll()
    for candidate in gathered { shareLocal(candidate) }
  }

  private func describe(
    _ kind: SignedDescription.Kind, challenge: Challenge, sdp: String
  ) -> SignedDescription {
    SignedDescription(
      kind: kind, machineId: identity.machineId, sessionId: identity.sessionId,
      attempt: request.attempt, challenge: challenge, sdp: sdp)
  }

  private func addRemote(_ candidate: IceCandidate?) {
    guard acceptsRemoteCandidates, let transport else {
      remoteCandidates.append(candidate)
      return
    }
    Task {
      do {
        try await transport.add(candidate)
      } catch {
        if !isConnected { end(.route(.connectionFailed)) }
      }
    }
  }

  private func shareLocal(_ candidate: IceCandidate?) {
    guard hasAnswered else {
      localCandidates.append(candidate)
      return
    }
    send(
      .candidate(
        SessionCandidate(
          sessionId: identity.sessionId, attempt: request.attempt, candidate: candidate)))
  }

  private func receive(_ event: PeerEvent) {
    guard !isOver else { return }
    switch event {
    case .state(let state): follow(state)
    case .candidate(let candidate): shareLocal(candidate)
    case .controlOpened: onControlOpened()
    case .controlClosed: expectDrop(within: timing.endReasonGrace)
    case .control(let text):
      if let message = try? ControlFromHost(text: text) { onControl(message) }
    case .pointer(let data): if let packet = PointerPacket(data) { onPointer(packet) }
    }
  }

  private func follow(_ state: TransportState) {
    switch state {
    case .connected:
      routeTimer.cancel()
      dropTimer.cancel()
      guard !isConnected else { return }
      isConnected = true
      onConnected()
    case .disconnected:
      if isConnected { expectDrop(within: timing.disconnectGrace) }
    case .failed, .closed:
      lose()
    case .connecting:
      break
    }
  }
}
