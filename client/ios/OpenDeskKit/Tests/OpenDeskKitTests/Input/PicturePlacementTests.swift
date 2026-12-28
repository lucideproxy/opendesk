import CoreGraphics
import Testing

@testable import OpenDeskKit

struct PicturePlacementTests {
  private let screen = CGRect(x: 0, y: 0, width: 800, height: 600)

  private func placed(_ picture: CGSize = CGSize(width: 1600, height: 1200)) -> PicturePlacement {
    var placement = PicturePlacement()
    placement.fit(picture, into: screen, visible: screen)
    return placement
  }

  private func pinched(_ from: CGFloat, _ to: CGFloat, at x: CGFloat = 400) -> PicturePlacement {
    var placement = placed()
    placement.pinch(
      from: FingerPair(CGPoint(x: x - from, y: 300), CGPoint(x: x + from, y: 300)),
      to: FingerPair(CGPoint(x: x - to, y: 300), CGPoint(x: x + to, y: 300)))
    return placement
  }

  @Test func aWidePictureIsCentredBetweenBars() {
    #expect(
      placed(CGSize(width: 1600, height: 800)).frame
        == CGRect(x: 0, y: 100, width: 800, height: 400))
  }

  @Test func pinchingZoomsAroundTheFingers() {
    let placement = pinched(50, 100)
    #expect(placement.scale == 2)
    #expect(placement.frame == CGRect(x: -400, y: -300, width: 1600, height: 1200))
    #expect(pinched(50, 100, at: 200).fraction(at: CGPoint(x: 200, y: 300)).x == 0.25)
  }

  @Test func zoomStaysBetweenTheWholePictureAndSixTimes() {
    #expect(pinched(100, 20).frame == screen)
    #expect(pinched(10, 400).scale == PicturePlacement.largestScale)
  }

  @Test func theZoomedPictureCannotLeaveTheScreen() {
    var placement = pinched(50, 100)
    placement.pan(by: CGVector(dx: 5000, dy: -5000))
    #expect(placement.frame.origin == CGPoint(x: 0, y: -600))
  }

  @Test func theKeyboardKeepsThePicturesSizeAndMovesTheCursorIntoView() {
    var placement = placed()
    let room = CGRect(x: 0, y: 0, width: 800, height: 250)
    placement.fit(CGSize(width: 1600, height: 1200), into: screen, visible: room)
    #expect(placement.frame.size == screen.size)
    placement.reveal(CGPoint(x: 0.5, y: 0.95), margin: 40)
    #expect(room.insetBy(dx: 0, dy: 20).contains(placement.point(at: CGPoint(x: 0.5, y: 0.95))))
    placement.fit(CGSize(width: 1600, height: 1200), into: screen, visible: screen)
    #expect(placement.frame == screen)
  }

  @Test func turningTheScreenKeepsWhatWasInTheMiddle() {
    var placement = pinched(50, 200, at: 200)
    let before = placement.fraction(at: CGPoint(x: 400, y: 300))
    let turned = CGRect(x: 0, y: 0, width: 600, height: 800)
    placement.fit(CGSize(width: 1600, height: 1200), into: turned, visible: turned)
    let after = placement.fraction(at: CGPoint(x: 300, y: 400))
    #expect(placement.scale == 4)
    #expect(abs(after.x - before.x) < 0.001 && abs(after.y - before.y) < 0.001)
  }

  @Test func nothingIsPlacedWithoutAPicture() {
    var placement = PicturePlacement()
    placement.fit(.zero, into: screen, visible: screen)
    placement.pan(by: CGVector(dx: 10, dy: 10))
    placement.reveal(CGPoint(x: 1, y: 1), margin: 10)
    #expect(placement.isEmpty)
    #expect(placement.fraction(at: .zero) == CGPoint(x: 0.5, y: 0.5))
  }
}
