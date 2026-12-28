import CoreGraphics
import Testing

@testable import OpenDeskKit

@MainActor
struct TrackpadModeTests {
  private let stage = InputStage(mode: .trackpad)

  private func swipe(by distance: Double, in seconds: Double) -> Double {
    let steps = 20
    let before = stage.control.cursor.x
    stage.touch(100, 100)
    for step in 1...steps {
      stage.scheduler.advance(by: seconds / Double(steps))
      stage.slide(100 + distance * Double(step) / Double(steps), 100)
    }
    stage.lift(100 + distance, 100)
    return (stage.control.cursor.x - before) * 800
  }

  @Test func aFingerMovesTheCursorFromWhereItIs() {
    _ = swipe(by: 80, in: 1)
    #expect(stage.control.cursor.x > 0.5)
    #expect(stage.control.cursor.y == 0.5)
    #expect(stage.output.messages.isEmpty)
    #expect(!stage.output.packets.isEmpty)
  }

  @Test func aFastSwipeGoesFurtherThanASlowOneOfTheSameLength() {
    let slow = swipe(by: 100, in: 2)
    stage.control.hover(at: CGPoint(x: 100, y: 300))
    stage.scheduler.advance(by: 1)
    let fast = swipe(by: 100, in: 0.08)
    #expect(slow < 100)
    #expect(fast > 200)
  }

  @Test func theCursorStopsAtTheEdge() {
    for _ in 0..<10 { _ = swipe(by: 300, in: 0.1) }
    #expect(stage.control.cursor.x == 1)
  }

  @Test func aTapClicksAtTheCursorNotUnderTheFinger() {
    stage.tap(20, 20)
    #expect(stage.output.takeSummary() == ["+left"])
    stage.scheduler.advance(by: 0.2)
    #expect(
      stage.output.take() == [
        .button(.left, isDown: false, at: DisplayPoint(x: 32_768, y: 32_768))
      ])
  }

  @Test func twoQuickTapsAreTwoClicks() {
    stage.tap(20, 20)
    stage.scheduler.advance(by: 0.1)
    stage.tap(20, 20)
    stage.scheduler.advance(by: 0.3)
    #expect(stage.output.takeSummary() == ["+left", "-left", "+left", "-left"])
  }

  @Test func aLongRestIsNotATap() {
    stage.touch(20, 20)
    stage.scheduler.advance(by: 0.6)
    stage.lift(20, 20)
    stage.scheduler.advance(by: 0.6)
    #expect(stage.output.messages.isEmpty)
  }

  @Test func tapThenHoldDrags() {
    stage.tap(20, 20)
    stage.scheduler.advance(by: 0.05)
    stage.touch(20, 20)
    stage.scheduler.advance(by: 0.3)
    #expect(stage.holds == 1)
    #expect(stage.output.takeSummary() == ["+left"])
    stage.scheduler.advance(by: 1)
    stage.slide(80, 20)
    #expect(stage.output.messages.isEmpty)
    stage.lift(80, 20)
    #expect(stage.output.takeSummary() == ["-left"])
    #expect(stage.control.cursor.x > 0.5)
  }

  @Test func tapThenMoveAtOnceDragsToo() {
    stage.tap(20, 20)
    stage.scheduler.advance(by: 0.05)
    stage.touch(20, 20)
    stage.scheduler.advance(by: 0.02)
    stage.slide(60, 20)
    stage.scheduler.advance(by: 1)
    #expect(stage.output.takeSummary() == ["+left"])
    stage.lift(60, 20)
    #expect(stage.output.takeSummary() == ["-left"])
  }

  @Test func aTwoFingerTapRightClicksAtTheCursor() {
    stage.touch(100, 100, finger: 1)
    stage.touch(160, 100, finger: 2)
    stage.scheduler.advance(by: 0.08)
    stage.lift(100, 100, finger: 1)
    stage.lift(160, 100, finger: 2)
    #expect(stage.output.messages == click(.right, x: 32_768, y: 32_768))
  }

  @Test func twoFingersScrollAndGlide() {
    stage.touch(100, 300, finger: 1)
    stage.touch(160, 300, finger: 2)
    for step in 1...6 {
      stage.scheduler.advance(by: 0.01)
      stage.slide(100, 300 - Double(step) * 10, finger: 1)
      stage.slide(160, 300 - Double(step) * 10, finger: 2)
    }
    let total = wheels(stage.output.take()).reduce(0) { $0 + $1.dy }
    #expect((40...60).contains(total))
    stage.lift(100, 240, finger: 1)
    stage.lift(160, 240, finger: 2)
    #expect(stage.ticker.isRunning)
    #expect(stage.control.placement.scale == 1)
  }

  @Test func twoFingersMovingApartZoomInsteadOfScrolling() {
    stage.touch(380, 300, finger: 1)
    stage.touch(420, 300, finger: 2)
    for step in 1...10 {
      stage.slide(380 - Double(step) * 10, 300, finger: 1)
      stage.slide(420 + Double(step) * 10, 300, finger: 2)
    }
    #expect(stage.control.placement.scale > 2)
    #expect(stage.output.messages.isEmpty)
  }

  @Test func aZoomedPictureFollowsTheCursor() {
    stage.pinch(from: 50, to: 200)
    let scale = stage.control.placement.scale
    #expect(scale > 1.5)
    for _ in 0..<12 { _ = swipe(by: 200, in: 0.3) }
    #expect(stage.control.cursor.x == 1)
    #expect(stage.control.placement.scale == scale)
    #expect(abs(stage.control.placement.frame.maxX - 800) < 0.001)
  }
}
