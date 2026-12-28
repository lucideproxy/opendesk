import CoreGraphics
import Foundation
import Testing

@testable import OpenDeskKit

@MainActor
struct ConnectingTests {
  private let stage: SessionStage

  init() throws {
    stage = try SessionStage()
  }

  @Test func aSessionIsRequestedOfferedAnsweredAndConnected() async throws {
    stage.session.start()
    #expect(stage.session.state == .connecting(nil))
    #expect(stage.socket.url.path == "/api/signal/\(stage.machineId)")
    try stage.ready()
    #expect(stage.session.state == .connecting(.direct))
    #expect(stage.request.string("grant") == stage.socket.grant)
    #expect(stage.request["video"]?.string("cursor") == "local")
    #expect(
      stage.request["video"]?["codecs"]
        == .array([.string("h264-high"), .string("h264-baseline")]))
    try stage.ice()
    #expect(!stage.peer.configuration.relayOnly)
    try stage.offer()
    await stage.settle()
    #expect(stage.peer.offers == [SessionStage.offerSDP])
    stage.peer.onEvent(.state(.connected))
    #expect(
      stage.session.state == .connected(.direct, isRelayed: false, canControl: true))
    #expect(stage.session.control.isEnabled)
  }

  @Test func theAnswerIsSignedWithTheKeyNamedInTheGrant() async throws {
    try await stage.connect()
    let answer = try #require(stage.socket.sent("session.answer").first)
    let sdp = try #require(answer.string("sdp"))
    #expect(stage.peer.applied == [sdp])
    let claims = try #require(
      Base64URL.decode(String(stage.socket.grant.split(separator: ".")[1])))
    let viewerKey = try #require(
      JSONDecoder().decode(JSONValue.self, from: claims).string("vk").flatMap(PublicKey.init))
    let description = SignedDescription(
      kind: .answer, machineId: stage.machineId,
      sessionId: try #require(answer.string("sessionId").flatMap(Identifier.init)), attempt: 1,
      challenge: stage.hostChallenge, sdp: sdp)
    let signature = try #require(answer.string("signature").flatMap(Signature.init))
    #expect(description.isSigned(by: viewerKey, with: signature))
  }

  @Test func settingsAndTheScreensSizeAreSentAsSoonAsTheChannelOpens() async throws {
    stage.session.fitMonitor(to: CGSize(width: 402, height: 780))
    try await stage.connect()
    #expect(stage.peer.control.prefix(1).map { $0.string("type") } == ["ping"])
    let settings = try #require(stage.peer.control("settings").first)
    #expect(settings.integer("maxKbps") == 20_000)
    #expect(settings["size"]?.bool("keep") == false)
    let viewport = try #require(stage.peer.control("viewport").first)
    #expect(viewport.integer("width") == 402)
    #expect(viewport.integer("height") == 780)
  }

  @Test func routesAreTriedInOrderUntilOneConnects() async throws {
    stage.session.start()
    try stage.ready(["direct", "cloudflare", "coturn", "direct"])
    #expect(stage.request.string("route") == "direct")
    stage.scheduler.advance(by: 4)
    #expect(stage.request.string("route") == "cloudflare")
    #expect(stage.request.integer("attempt") == 2)
    try stage.reply("server.error", ["code": .string("relay-limit"), "message": .string("")])
    #expect(stage.request.string("route") == "coturn")
    try stage.ice()
    #expect(stage.peer.configuration.relayOnly)
    stage.peer.onEvent(.state(.failed))
    #expect(
      stage.session.state
        == .closed(
          .failed(
            .routesFailed([
              TriedRoute(route: .direct, reason: .timeout),
              TriedRoute(route: .cloudflare, reason: .relayLimit),
              TriedRoute(route: .coturn, reason: .connectionFailed),
            ]))))
    #expect(stage.session.attemptedRoutes == [.direct, .cloudflare, .coturn])
    #expect(stage.socket.sent("session.end").last?.string("code") == "route-failed")
    #expect(stage.socket.isClosed)
  }

  @Test func aLateErrorForAnEarlierAttemptIsIgnored() async throws {
    stage.session.start()
    try stage.ready(["direct", "coturn"])
    stage.scheduler.advance(by: 4)
    #expect(stage.request.integer("attempt") == 2)
    for code in ["route-unavailable", "rate-limited"] {
      try stage.reply(
        "server.error",
        ["code": .string(code), "message": .string(""), "attempt": .number(1)])
    }
    #expect(stage.session.state == .connecting(.coturn))
  }

  @Test func theRouteThatWorkedLastTimeGoesFirst() async throws {
    stage.routes.remembered[stage.machineId] = .cloudflare
    stage.session.start()
    try stage.ready(["direct", "cloudflare"])
    #expect(stage.request.string("route") == "cloudflare")
    try stage.ice()
    try stage.offer()
    await stage.settle()
    stage.peer.onEvent(.state(.connected))
    #expect(stage.routes.writes == 0)
    #expect(
      stage.session.state == .connected(.cloudflare, isRelayed: true, canControl: true))
  }

  @Test func aRememberedRouteTheServerNoLongerOffersIsIgnored() {
    #expect(orderRoutes([.direct, .coturn], startingWith: .cloudflare) == [.direct, .coturn])
    #expect(orderRoutes([.direct, .direct], startingWith: nil) == [.direct])
  }

  @Test func aRouteIsRememberedForTenMinutes() throws {
    let suite = "OpenDeskKitTests.\(UUID().uuidString)"
    let defaults = try #require(UserDefaults(suiteName: suite))
    defer { defaults.removePersistentDomain(forName: suite) }
    let routes = SavedRoutes(defaults: defaults)
    let now = Date()
    routes.remember(.coturn, for: stage.machineId, at: now)
    #expect(routes.recall(for: stage.machineId, at: now.addingTimeInterval(599)) == .coturn)
    #expect(routes.recall(for: stage.machineId, at: now.addingTimeInterval(601)) == nil)
    #expect(routes.recall(for: .random(), at: now) == nil)
  }

  @Test func candidatesWaitUntilTheOtherSideCanUseThem() async throws {
    let candidate = IceCandidate(candidate: "candidate:1", sdpMid: "0", sdpMLineIndex: 0)
    stage.session.start()
    try stage.ready()
    try stage.ice()
    try stage.reply("session.candidate", ["candidate": .null])
    stage.peer.onEvent(.candidate(candidate))
    await stage.settle()
    #expect(stage.peer.candidates.isEmpty)
    #expect(stage.socket.sent("session.candidate").isEmpty)
    try stage.offer()
    await stage.settle()
    #expect(stage.peer.candidates == [nil])
    let order = stage.socket.sent.compactMap { $0.string("type") }
    #expect(order == ["session.request", "session.answer", "session.candidate"])
  }

  @Test func anOfflineComputerIsToldAtOnce() throws {
    stage.session.start()
    try stage.ready(hostOnline: false)
    #expect(stage.session.state == .closed(.failed(.hostOffline)))
    #expect(stage.socket.sent.isEmpty)
  }

  @Test(arguments: [
    ("busy", SessionFailure.busy), ("unauthorized", .unauthorized),
    ("capture-unavailable", .captureUnavailable), ("unsupported-codec", .unsupportedCodec),
  ])
  func aRefusalNamesItsReason(code: String, failure: SessionFailure) throws {
    stage.session.start()
    try stage.ready()
    try stage.reply("session.reject", ["code": .string(code)])
    #expect(stage.session.state == .closed(.failed(failure)))
  }

  @Test func messagesForAnotherAttemptAreIgnored() throws {
    stage.session.start()
    try stage.ready()
    stage.scheduler.advance(by: 4)
    try stage.reply("session.reject", ["code": .string("busy"), "attempt": .number(1)])
    try stage.reply(
      "session.reject",
      ["code": .string("busy"), "sessionId": .string(Identifier.random().text)])
    #expect(stage.session.state == .connecting(.cloudflare))
  }

  @Test(arguments: [
    (SocketEnding.refused(status: 401), SessionFailure.unauthorized),
    (.refused(status: 403), .unauthorized), (.refused(status: 404), .hostUnknown),
    (.refused(status: 429), .rateLimited), (.refused(status: 502), .serverUnreachable),
    (.closed(code: 4001), .accessRemoved), (.closed(code: 1001), .serverUnreachable),
    (.failed, .serverUnreachable),
  ])
  func aSocketThatEndsSaysWhy(ending: SocketEnding, failure: SessionFailure) {
    stage.session.start()
    stage.socket.onEvent(.ended(ending))
    #expect(stage.session.state == .closed(.failed(failure)))
  }

  @Test func aSilentServerIsGivenUpOn() throws {
    stage.session.start()
    stage.scheduler.advance(by: 10)
    #expect(stage.session.state == .closed(.failed(.serverUnreachable)))
    #expect(stage.socket.isClosed)
  }

  @Test func leavingEndsTheSessionOnTheHost() async throws {
    try await stage.connect()
    stage.session.leave()
    #expect(stage.session.state == .closed(.left))
    #expect(stage.socket.sent("session.end").last?.string("code") == "viewer-left")
    #expect(stage.peer.isClosed)
    #expect(stage.socket.isClosed)
  }
}
