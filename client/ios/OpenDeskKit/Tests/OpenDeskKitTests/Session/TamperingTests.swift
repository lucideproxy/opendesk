import Testing

@testable import OpenDeskKit

@MainActor
struct TamperingTests {
  private let stage: SessionStage

  init() throws {
    stage = try SessionStage()
    stage.session.start()
    try stage.ready()
    try stage.ice()
  }

  private func expectRefusal() async {
    await stage.settle()
    #expect(stage.session.state == .closed(.failed(.tampered)))
    #expect(stage.peer.offers.isEmpty)
    #expect(stage.peer.isClosed)
    #expect(stage.socket.sent("session.answer").isEmpty)
    #expect(stage.socket.sent("session.end").last?.string("code") == "tampered")
    stage.scheduler.advance(by: 60)
    #expect(stage.sockets.count == 1)
  }

  @Test func anOfferSignedByAnotherKeyIsRefused() async throws {
    try stage.offer(signedBy: SigningKey())
    await expectRefusal()
  }

  @Test func anOfferChangedOnTheWayIsRefused() async throws {
    try stage.offer(sdp: SessionStage.offerSDP + "a=fingerprint:sha-256 00\r\n")
    await expectRefusal()
  }

  @Test func anOldOfferCannotBeReplayed() async throws {
    try stage.offer(challenge: .random())
    await expectRefusal()
  }

  @Test func onlyTheFirstOfferCounts() async throws {
    try stage.offer()
    try stage.offer(signedBy: SigningKey())
    await stage.settle()
    #expect(stage.peer.offers.count == 1)
    #expect(stage.session.state == .connecting(.direct))
  }
}
