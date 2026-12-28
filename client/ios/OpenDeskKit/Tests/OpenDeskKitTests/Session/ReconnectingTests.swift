import Testing

@testable import OpenDeskKit

@MainActor
struct ReconnectingTests {
  private let stage: SessionStage

  init() throws {
    stage = try SessionStage()
  }

  @Test func aLostConnectionIsReplacedByANewSession() async throws {
    try await stage.connect()
    let first = stage.request.string("sessionId")
    stage.peer.onEvent(.state(.failed))
    #expect(stage.session.state == .reconnecting(nil, retry: 1))
    #expect(!stage.session.control.isEnabled)
    #expect(stage.sockets.count == 1)
    stage.scheduler.advance(by: 0.25)
    #expect(stage.sockets.count == 2)
    try await stage.connect()
    #expect(stage.request.string("sessionId") != first)
    #expect(stage.grants == 2)
    #expect(stage.session.state.isConnected)
  }

  @Test func onlyConnectingAgainMakesANewKey() async throws {
    try await stage.connect()
    stage.peer.onEvent(.state(.failed))
    stage.scheduler.advance(by: 0.25)
    try await stage.connect()
    stage.session.pause()
    stage.session.resume()
    try await stage.connect()
    #expect(Set(stage.viewerKeys.map(\.text)).count == 1)
    try stage.reply("session.end", ["code": .string("replaced")])
    stage.session.start()
    #expect(stage.viewerKeys.count == 4)
    #expect(Set(stage.viewerKeys.map(\.text)).count == 2)
  }

  @Test func aShortInterruptionIsWaitedOut() async throws {
    try await stage.connect()
    stage.peer.onEvent(.state(.disconnected))
    stage.scheduler.advance(by: 2.9)
    stage.peer.onEvent(.state(.connected))
    stage.scheduler.advance(by: 5)
    #expect(stage.session.state.isConnected)
    stage.peer.onEvent(.state(.disconnected))
    stage.scheduler.advance(by: 3)
    #expect(stage.session.state == .reconnecting(nil, retry: 1))
  }

  @Test func itGivesUpAfterTheLastDelay() async throws {
    try await stage.connect()
    stage.peer.onEvent(.state(.failed))
    var attempts = 0
    while !stage.session.state.isClosed, attempts < 50 {
      attempts += 1
      stage.scheduler.advance(by: 20)
      if !stage.socket.isClosed { stage.socket.onEvent(.ended(.failed)) }
    }
    #expect(stage.sockets.count == 11)
    #expect(stage.session.state == .closed(.failed(.serverUnreachable)))
  }

  @Test func aSteadyConnectionStartsTheCountOver() async throws {
    try await stage.connect()
    stage.peer.onEvent(.state(.failed))
    stage.scheduler.advance(by: 1)
    try await stage.connect()
    stage.peer.onEvent(.state(.failed))
    #expect(stage.session.state == .reconnecting(nil, retry: 2))
    stage.scheduler.advance(by: 1)
    try await stage.connect()
    for _ in 0..<11 {
      stage.scheduler.advance(by: 1)
      stage.socket.onEvent(.text("pong"))
    }
    stage.peer.onEvent(.state(.failed))
    #expect(stage.session.state == .reconnecting(nil, retry: 1))
  }

  @Test func delaysGrowAndAreSpread() {
    let timing = SessionTiming()
    #expect(timing.retryDelay(0, random: 0) == 0)
    #expect(timing.retryDelay(0, random: 1) == 0.5)
    #expect(timing.retryDelay(5, random: 0.5) == 8)
    #expect(abs((timing.retryDelay(5, random: 0) ?? 0) - 6.4) < 0.001)
    #expect(timing.retryDelay(10, random: 0.5) == nil)
  }

  @Test(arguments: [
    ("replaced", SessionFailure.replaced), ("host-stopped", .hostStopped),
    ("access-removed", .accessRemoved), ("tampered", .tampered),
  ])
  func endingsThatMeanItAreFinal(code: String, failure: SessionFailure) async throws {
    try await stage.connect()
    try stage.reply("session.end", ["code": .string(code)])
    #expect(stage.session.state == .closed(.failed(failure)))
    stage.scheduler.advance(by: 60)
    #expect(stage.sockets.count == 1)
  }

  @Test func aServerThatForgetsTheComputerWhileReconnectingIsAskedAgain() async throws {
    try await stage.connect()
    stage.socket.onEvent(.ended(.closed(code: 1001)))
    stage.scheduler.advance(by: 1)
    stage.socket.onEvent(.ended(.refused(status: 404)))
    #expect(stage.session.state == .reconnecting(nil, retry: 2))
    stage.scheduler.advance(by: 1)
    try await stage.connect()
    #expect(stage.session.state.isConnected)
  }

  @Test func removedAccessCountsForEveryAttempt() async throws {
    try await stage.connect()
    try stage.reply("session.end", ["code": .string("access-removed"), "attempt": .number(9)])
    #expect(stage.session.state == .closed(.failed(.accessRemoved)))
  }

  @Test func theHostGoingOfflineOnlyMattersBeforeConnecting() async throws {
    try await stage.connect()
    try stage.socket.deliver(["type": .string("server.presence"), "hostOnline": .bool(false)])
    #expect(stage.session.state.isConnected)
  }

  @Test func aServerThatStopsAnsweringIsNoticed() async throws {
    try await stage.connect()
    stage.scheduler.advance(by: 10)
    #expect(stage.socket.pings == 1)
    stage.socket.onEvent(.text("pong"))
    stage.scheduler.advance(by: 10)
    #expect(stage.session.state.isConnected)
    stage.scheduler.advance(by: 10)
    #expect(stage.session.state == .reconnecting(nil, retry: 1))
  }

  @Test func aClosedChannelWaitsForTheReasonThenReconnects() async throws {
    try await stage.connect()
    stage.peer.onEvent(.controlClosed)
    stage.scheduler.advance(by: 0.4)
    #expect(stage.session.state.isConnected)
    stage.scheduler.advance(by: 0.1)
    #expect(stage.session.state == .reconnecting(nil, retry: 1))
  }

  @Test func leavingWhileWaitingStopsTheRetries() async throws {
    try await stage.connect()
    stage.peer.onEvent(.state(.failed))
    stage.session.leave()
    stage.scheduler.advance(by: 60)
    #expect(stage.sockets.count == 1)
    #expect(stage.session.state == .closed(.left))
  }

  @Test func aSessionCanBeStartedAgainAfterItClosed() async throws {
    stage.session.start()
    try stage.ready(hostOnline: false)
    stage.session.start()
    #expect(stage.session.state == .connecting(nil))
    try await stage.connect()
    #expect(stage.session.state.isConnected)
  }

  @Test func pausingLeavesAndResumingConnectsAtOnce() async throws {
    try await stage.connect()
    stage.session.pause()
    #expect(stage.socket.sent("session.end").last?.string("code") == "viewer-left")
    #expect(stage.socket.isClosed)
    stage.scheduler.advance(by: 600)
    #expect(stage.sockets.count == 1)
    stage.session.resume()
    #expect(stage.sockets.count == 2)
    #expect(stage.session.state == .reconnecting(nil, retry: 0))
    try await stage.connect()
    #expect(stage.session.state.isConnected)
  }

  @Test func aSessionTakenOverWhilePausedStaysWithTheOtherDevice() async throws {
    try await stage.connect()
    stage.session.pause()
    stage.session.resume()
    try stage.ready()
    try stage.reply("session.end", ["code": .string("replaced")])
    #expect(stage.session.state == .closed(.failed(.replaced)))
    stage.scheduler.advance(by: 60)
    stage.session.resume()
    #expect(stage.sockets.count == 2)
  }

  @Test func pausingAClosedSessionDoesNotReviveIt() async throws {
    stage.session.start()
    try stage.ready(hostOnline: false)
    stage.session.pause()
    stage.session.resume()
    #expect(stage.session.state == .closed(.failed(.hostOffline)))
  }
}
