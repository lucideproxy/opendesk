import CoreGraphics
import Testing

@testable import OpenDeskKit

@MainActor
struct TouchModeTests {
  private let stage = InputStage()

  @Test func aTapClicksWhereItStarted() {
    stage.touch(400, 300)
    #expect(stage.output.messages.isEmpty)
    stage.slide(404, 303)
    stage.lift(404, 303)
    #expect(stage.output.messages == click(.left, x: 32_768, y: 32_768))
  }

  @Test func aQuickSecondTapNearbyLandsOnTheSameSpot() {
    stage.tap(400, 300)
    stage.scheduler.advance(by: 0.1)
    stage.tap(412, 308)
    let once = click(.left, x: 32_768, y: 32_768)
    #expect(stage.output.take() == once + once)
    stage.scheduler.advance(by: 2)
    stage.tap(420, 300)
    #expect(stage.output.take() != once)
  }

  @Test func holdingStillRightClicksOnRelease() {
    stage.touch(400, 300)
    stage.scheduler.advance(by: 0.5)
    #expect(stage.holds == 1)
    #expect(stage.output.messages.isEmpty)
    stage.lift(400, 300)
    #expect(stage.output.messages == click(.right, x: 32_768, y: 32_768))
  }

  @Test func holdingAndThenMovingDrags() {
    stage.touch(400, 300)
    stage.scheduler.advance(by: 0.5)
    stage.slide(600, 300)
    stage.lift(600, 300)
    #expect(
      stage.output.messages == [
        .button(.left, isDown: true, at: DisplayPoint(x: 32_768, y: 32_768)),
        .button(.left, isDown: false, at: DisplayPoint(x: 49_151, y: 32_768)),
      ])
    #expect(
      stage.output.packets.last
        == .absolute(sequence: 1, DisplayPoint(x: 49_151, y: 32_768)))
  }

  @Test func aSwipeScrollsWhatIsUnderItAtTheSpeedOfTheFinger() {
    let stage = InputStage(hostWidth: 1600)
    stage.touch(400, 300)
    stage.slide(400, 270)
    stage.slide(410, 250)
    #expect(
      stage.output.messages == [.wheel(dx: 0, dy: 60), .wheel(dx: -20, dy: 40)])
    #expect(
      stage.output.packets.first
        == .absolute(sequence: 1, DisplayPoint(x: 32_768, y: 32_768)))
  }

  @Test func aFlickKeepsScrollingUntilATapStopsItWithoutClicking() throws {
    stage.flick()
    _ = stage.output.take()
    stage.tick()
    stage.tick()
    let glide = wheels(stage.output.take())
    #expect(glide.count == 2)
    #expect(try #require(glide.first).dy > (try #require(glide.last)).dy)
    #expect(try #require(glide.last).dy > 0)
    stage.tap(400, 300)
    stage.tick()
    #expect(stage.output.messages.isEmpty)
  }

  @Test func aGlideComesToRest() {
    stage.flick()
    var frames = 0
    while stage.ticker.isRunning, frames < 1000 {
      stage.tick()
      frames += 1
    }
    #expect(frames < 200)
  }

  @Test func aMouseStopsAGlide() {
    stage.flick()
    stage.control.hover(at: CGPoint(x: 100, y: 200))
    #expect(!stage.ticker.isRunning)
  }

  @Test func aSecondFingerDropsTheDrag() {
    stage.touch(400, 300)
    stage.scheduler.advance(by: 0.5)
    stage.slide(600, 300)
    _ = stage.output.take()
    stage.touch(100, 100, finger: 2)
    #expect(stage.output.takeSummary() == ["-left"])
    stage.lift(100, 100, finger: 2)
    stage.lift(600, 300)
    #expect(stage.output.messages.isEmpty)
  }

  @Test func givingUpControlDropsWhatIsHeldAndSendsNothingMore() {
    stage.touch(400, 300)
    stage.scheduler.advance(by: 0.5)
    stage.slide(600, 300)
    _ = stage.output.take()
    stage.control.isEnabled = false
    #expect(stage.output.takeSummary() == ["-left"])
    stage.lift(600, 300)
    stage.tap(400, 300)
    stage.control.press(.left, at: CGPoint(x: 400, y: 300))
    stage.control.turnWheel(by: CGVector(dx: 0, dy: 10))
    stage.control.screenKeyboard.press(.escape)
    #expect(stage.output.messages.isEmpty)
  }
}
