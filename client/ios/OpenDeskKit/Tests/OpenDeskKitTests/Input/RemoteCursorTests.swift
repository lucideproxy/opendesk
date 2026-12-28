import CoreGraphics
import Foundation
import Testing

@testable import OpenDeskKit

@MainActor
struct RemoteCursorTests {
  private let arrow = CursorShape(
    id: 1, width: 20, height: 30, hotspotX: 4, hotspotY: 6, image: Data())

  private func packet(_ sequence: UInt32, _ x: Double, _ y: Double) -> PointerPacket {
    .absolute(sequence: sequence, DisplayPoint(fractionX: x, fractionY: y))
  }

  @Test func theCursorIsDrawnAtItsHotspotInThePicturesScale() throws {
    let stage = InputStage(hostWidth: 1600)
    stage.control.receive(.cursorShape(arrow))
    #expect(stage.control.drawnCursor == nil)
    stage.control.receive(packet(1, 1, 0))
    let drawn = try #require(stage.control.drawnCursor)
    #expect(drawn.frame == CGRect(x: 798, y: -3, width: 10, height: 15))
  }

  @Test func onATrackpadASmallCursorStaysBigEnoughToSee() throws {
    let stage = InputStage(mode: .trackpad, hostWidth: 8000)
    stage.control.receive(.cursorShape(arrow))
    stage.control.receive(packet(1, 0.5, 0.5))
    #expect(try #require(stage.control.drawnCursor).frame.width == 14)
  }

  @Test func aHiddenOrStreamedCursorIsNotDrawn() {
    let stage = InputStage()
    stage.control.receive(.cursorShape(arrow))
    stage.control.receive(packet(1, 0.5, 0.5))
    #expect(stage.control.drawnCursor != nil)
    stage.control.receive(.cursor(.hidden))
    #expect(stage.control.drawnCursor == nil)
    stage.control.receive(.cursor(.video))
    #expect(stage.control.drawnCursor == nil)
  }

  @Test func oldPositionsAreIgnored() {
    let stage = InputStage()
    stage.control.receive(packet(5, 0.25, 0.25))
    stage.control.receive(packet(4, 0.75, 0.75))
    #expect(abs(stage.control.cursor.x - 0.25) < 0.001)
  }

  @Test func theHostsReportWaitsWhileThePointerIsMovedHere() {
    let stage = InputStage()
    stage.control.hover(at: CGPoint(x: 400, y: 300))
    stage.control.receive(packet(1, 0.1, 0.1))
    #expect(stage.control.cursor == CGPoint(x: 0.5, y: 0.5))
    stage.scheduler.advance(by: 0.5)
    stage.control.receive(packet(2, 0.1, 0.1))
    #expect(abs(stage.control.cursor.x - 0.1) < 0.001)
  }

  @Test func aNewConnectionForgetsTheOldCursor() {
    let stage = InputStage()
    stage.control.receive(.cursorShape(arrow))
    stage.control.receive(packet(9, 0.5, 0.5))
    stage.control.startOver()
    #expect(stage.control.drawnCursor == nil)
    stage.control.receive(packet(1, 0.2, 0.2))
    #expect(abs(stage.control.cursor.x - 0.2) < 0.001)
  }

  @Test func viewOnlyStillZoomsAndPans() {
    let stage = InputStage()
    stage.control.isEnabled = false
    stage.pinch(from: 50, to: 100)
    #expect(stage.control.placement.scale == 2)
    let before = stage.control.placement.frame.minX
    stage.touch(400, 300)
    stage.slide(430, 300)
    stage.lift(430, 300)
    #expect(stage.control.placement.frame.minX == before + 30)
    #expect(stage.output.messages.isEmpty)
    #expect(stage.output.packets.isEmpty)
  }
}

@MainActor
struct WheelTests {
  @Test func aTrackpadSwipeCoastsUntilSomethingElseHappens() {
    let stage = InputStage()
    for _ in 0..<4 {
      stage.scheduler.advance(by: 0.016)
      stage.control.swipeWheel(by: CGVector(dx: 0, dy: 20), at: stage.scheduler.now)
    }
    stage.control.letGoOfWheel(at: stage.scheduler.now)
    #expect(stage.ticker.isRunning)
    stage.tick()
    let turned = wheels(stage.output.messages)
    #expect(turned.count == 5)
    #expect((turned.last?.dy ?? 0) > 0)
    stage.touch(100, 100)
    #expect(!stage.ticker.isRunning)
  }
}
