import CoreGraphics
import Foundation

@MainActor
final class TouchGestures: FingerGestures {
  private enum Gesture {
    case none, press, hold, drag, scroll, pinch, ignored
  }

  static let steadyDistance: CGFloat = 10
  static let holdDelay: TimeInterval = 0.5
  static let doubleTapDelay: TimeInterval = 0.4
  static let doubleTapDistance: CGFloat = 24

  private let pointer: RemotePointer
  private unowned let target: any GestureTarget
  private let holdTimer: OneShot
  private var glide: Glide!
  private var fingers = Fingers()
  private var gesture = Gesture.none
  private var start = CGPoint.zero
  private var isStoppingGlide = false
  private var lastTap: (at: CGPoint, time: TimeInterval)?

  init(
    pointer: RemotePointer, target: any GestureTarget, ticker: any FrameTicker,
    scheduler: any Scheduler
  ) {
    self.pointer = pointer
    self.target = target
    holdTimer = OneShot(on: scheduler)
    glide = Glide(ticker: ticker) { [unowned self] delta in
      target.moveCursor(to: target.placement.fraction(at: start))
      target.scroll(by: delta)
    }
  }

  func touch(_ finger: Finger, at time: TimeInterval) {
    fingers.place(finger)
    holdTimer.cancel()
    guard fingers.count == 1 else {
      dropDrag()
      glide.stop()
      gesture = fingers.count == 2 ? .pinch : .ignored
      return
    }
    isStoppingGlide = glide.stop()
    start = finger.position
    gesture = .press
    holdTimer.start(after: Self.holdDelay) { [weak self] in
      self?.gesture = .hold
      self?.target.confirmHold()
    }
  }

  func slide(_ finger: Finger, at time: TimeInterval) {
    let before = fingers.pair
    guard let previous = fingers.move(finger) else { return }
    if gesture == .press || gesture == .hold { beginMoving(to: finger.position) }
    switch gesture {
    case .drag:
      target.moveCursor(to: target.placement.fraction(at: finger.position))
    case .scroll:
      glide.follow(previous - finger.position, at: time)
    case .pinch:
      if let before, let after = fingers.pair { target.pinch(from: before, to: after) }
    case .none, .press, .hold, .ignored:
      break
    }
  }

  func lift(_ finger: Finger, at time: TimeInterval) {
    guard fingers.remove(finger) else { return }
    holdTimer.cancel()
    switch gesture {
    case .press where !isStoppingGlide: tap(at: time)
    case .hold: pointer.click(.right, at: target.placement.fraction(at: start))
    case .drag: pointer.release(.left, at: target.placement.fraction(at: finger.position))
    case .scroll: glide.letGo(at: time)
    case .none, .press, .pinch, .ignored: break
    }
    gesture = fingers.isEmpty ? .none : .ignored
  }

  func stopGliding() {
    glide.stop()
  }

  func cancel() {
    holdTimer.cancel()
    dropDrag()
    glide.stop()
    fingers.removeAll()
    gesture = .none
  }

  private func beginMoving(to position: CGPoint) {
    guard start.distance(to: position) > Self.steadyDistance else { return }
    holdTimer.cancel()
    guard gesture == .hold else {
      gesture = .scroll
      return
    }
    gesture = .drag
    pointer.press(.left, at: target.placement.fraction(at: start))
  }

  private func tap(at time: TimeInterval) {
    var place = start
    if let lastTap, time - lastTap.time <= Self.doubleTapDelay,
      lastTap.at.distance(to: start) <= Self.doubleTapDistance
    {
      place = lastTap.at
    }
    lastTap = (place, time)
    pointer.click(.left, at: target.placement.fraction(at: place))
  }

  private func dropDrag() {
    if gesture == .drag { pointer.releaseAll() }
  }
}
