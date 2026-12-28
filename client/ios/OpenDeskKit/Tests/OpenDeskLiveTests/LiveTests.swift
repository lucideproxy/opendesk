import CoreGraphics
import Foundation
import Testing

@testable import OpenDeskKit

@MainActor
@Suite(.serialized, .enabled(if: LiveSettings.current != nil))
struct LiveTests {
  @Test(.timeLimit(.minutes(2)))
  func aComputerIsPairedWatchedControlledAndTakenAway() async throws {
    let stage = try LiveStage(#require(LiveSettings.current))
    defer { stage.forget() }
    let machine = try await stage.signUpAndPair()
    let session = try stage.session(for: machine)
    session.fitMonitor(to: CGSize(width: 402, height: 780))
    session.start()
    try await stage.until("a connection") { session.state.isConnected }
    try await stage.until("moving pictures") { stage.pictures.seen.count > 120 }

    let ages = stage.pictures.seen.suffix(100).map(\.ageMs).sorted()
    let sizes = Set(stage.pictures.seen.map { "\($0.width)x\($0.height)" })
    print("LIVE delay median \(ages[50]) ms, p95 \(ages[95]) ms, sizes \(sizes)")
    #expect(ages[50] < 60)
    #expect(stage.pictures.unreadable < 10)

    try await control(session, stage)
    try await stage.until("stats") { session.samples.count > 1 }
    print("LIVE stats \(String(describing: session.samples.last))")

    session.pause()
    stage.pictures.forget()
    session.resume()
    try await stage.until("a connection after a pause") { session.state.isConnected }
    try await stage.until("pictures after a pause") { !stage.pictures.seen.isEmpty }

    try await stage.account.signOut()
    try await stage.until("the session to be taken away") { session.state.isClosed }
    #expect(session.state == .closed(.failed(.accessRemoved)))
  }

  private func control(_ session: ViewerSession, _ stage: LiveStage) async throws {
    let room = CGRect(x: 0, y: 0, width: 800, height: 600)
    try await stage.until("control") { session.control.isEnabled }
    session.control.layOut(
      picture: CGSize(width: 800, height: 600), restingRoom: room, visibleRoom: room)
    let finger = Finger(id: 1, position: CGPoint(x: 200, y: 150))
    session.control.touch(finger, at: 1)
    session.control.lift(finger, at: 1.05)
    session.control.screenKeyboard.textChanged(
      to: ScreenKeyboard.padding + "Zoë", isComposing: false)
    session.control.screenKeyboard.toggle(.control)
    session.control.screenKeyboard.press(.arrowLeft)
    session.control.turnWheel(by: CGVector(dx: 0, dy: 42))
    try await stage.until("the input to arrive") {
      try stage.events().contains { $0["type"] as? String == "wheel" }
    }
    let events = try stage.events()
    let move = try #require(events.first { $0["type"] as? String == "move" })
    #expect(abs((move["x"] as? Double ?? 0) - 0.25) < 0.001)
    #expect(events.compactMap { $0["down"] as? Bool }.prefix(2) == [true, false])
    #expect(events.contains { $0["text"] as? String == "Zoë" })
    let codes = events.compactMap { $0["code"] as? String }
    #expect(codes == ["ControlLeft", "ArrowLeft", "ArrowLeft", "ControlLeft"])
  }
}
