import CoreGraphics
import Foundation

@MainActor
final class LookGestures: FingerGestures {
  private unowned let target: any GestureTarget
  private var fingers = Fingers()

  init(target: any GestureTarget) {
    self.target = target
  }

  func touch(_ finger: Finger, at time: TimeInterval) {
    fingers.place(finger)
  }

  func slide(_ finger: Finger, at time: TimeInterval) {
    let before = fingers.pair
    guard let previous = fingers.move(finger) else { return }
    if let before, let after = fingers.pair {
      target.pinch(from: before, to: after)
    } else if fingers.count == 1 {
      target.pan(by: finger.position - previous)
    }
  }

  func lift(_ finger: Finger, at time: TimeInterval) {
    fingers.remove(finger)
  }

  func stopGliding() {}

  func cancel() {
    fingers.removeAll()
  }
}
