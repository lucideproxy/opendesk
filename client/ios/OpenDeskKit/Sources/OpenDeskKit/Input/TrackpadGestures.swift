import CoreGraphics
import Foundation

@MainActor
final class TrackpadGestures: FingerGestures {
  private enum Gesture {
    case none, press, move, tapAgain, drag, pair, scroll, pinch, ignored
  }

  static let steadyDistance: CGFloat = 6
  static let longestTap: TimeInterval = 0.3
  static let clickLength: TimeInterval = 0.14
  static let tapAgainDelay: TimeInterval = 0.3
  static let dragHoldDelay: TimeInterval = 0.2
  static let pinchDistance: CGFloat = 24
  static let scrollDistance: CGFloat = 8

  private let pointer: RemotePointer
  private unowned let target: any GestureTarget
  private let releaseTimer: OneShot
  private let holdTimer: OneShot
  private var glide: Glide!
  private var fingers = Fingers()
  private var gesture = Gesture.none
  private var start = CGPoint.zero
  private var startPair: FingerPair?
  private var startedAt: TimeInterval = 0
  private var lastTapAt: TimeInterval?
  private var slidAt: TimeInterval = 0
  private var isStoppingGlide = false

  init(
    pointer: RemotePointer, target: any GestureTarget, ticker: any FrameTicker,
    scheduler: any Scheduler
  ) {
    self.pointer = pointer
    self.target = target
    releaseTimer = OneShot(on: scheduler)
    holdTimer = OneShot(on: scheduler)
    glide = Glide(ticker: ticker) { target.scroll(by: $0) }
  }

  func touch(_ finger: Finger, at time: TimeInterval) {
    fingers.place(finger)
    holdTimer.cancel()
    switch fingers.count {
    case 1: touchFirst(finger, at: time)
    case 2: touchSecond(at: time)
    default:
      letGoOfButton()
      gesture = .ignored
    }
  }

  func slide(_ finger: Finger, at time: TimeInterval) {
    let before = fingers.pair
    let elapsed = time - slidAt
    guard let previous = fingers.move(finger) else { return }
    slidAt = time
    if gesture == .press || gesture == .tapAgain { beginMoving(to: finger.position) }
    if gesture == .pair { decidePair() }
    switch gesture {
    case .move, .drag:
      moveCursor(by: finger.position - previous, over: elapsed)
    case .scroll:
      if let before, let after = fingers.pair {
        glide.follow(before.middle - after.middle, at: time)
      }
    case .pinch:
      if let before, let after = fingers.pair { target.pinch(from: before, to: after) }
    case .none, .press, .tapAgain, .pair, .ignored:
      break
    }
  }

  func lift(_ finger: Finger, at time: TimeInterval) {
    guard fingers.remove(finger) else { return }
    holdTimer.cancel()
    let isTap = time - startedAt <= Self.longestTap
    switch gesture {
    case .press where isTap && !isStoppingGlide: tap(at: time)
    case .tapAgain: tapAgain(at: time)
    case .drag: letGoOfButton()
    case .pair where isTap: pointer.click(.right, at: target.cursor)
    case .scroll: glide.letGo(at: time)
    case .none, .press, .move, .pair, .pinch, .ignored: break
    }
    gesture = fingers.isEmpty ? .none : .ignored
  }

  func stopGliding() {
    glide.stop()
  }

  func cancel() {
    holdTimer.cancel()
    letGoOfButton()
    glide.stop()
    fingers.removeAll()
    gesture = .none
    lastTapAt = nil
  }

  private func touchFirst(_ finger: Finger, at time: TimeInterval) {
    isStoppingGlide = glide.stop()
    start = finger.position
    startedAt = time
    slidAt = time
    guard let lastTapAt, time - lastTapAt <= Self.tapAgainDelay else {
      gesture = .press
      return
    }
    gesture = .tapAgain
    releaseTimer.cancel()
    holdTimer.start(after: Self.dragHoldDelay) { [weak self] in
      self?.beginDrag()
      self?.target.confirmHold()
    }
  }

  private func touchSecond(at time: TimeInterval) {
    letGoOfButton()
    glide.stop()
    startPair = fingers.pair
    startedAt = time
    gesture = .pair
  }

  private func beginMoving(to position: CGPoint) {
    guard start.distance(to: position) > Self.steadyDistance else { return }
    if gesture == .tapAgain {
      beginDrag()
    } else {
      gesture = .move
    }
  }

  private func beginDrag() {
    holdTimer.cancel()
    gesture = .drag
    if !pointer.isHolding { pointer.press(.left, at: target.cursor) }
  }

  private func decidePair() {
    guard let startPair, let pair = fingers.pair else { return }
    if abs(pair.span - startPair.span) > Self.pinchDistance {
      gesture = .pinch
    } else if pair.middle.distance(to: startPair.middle) > Self.scrollDistance {
      gesture = .scroll
    }
  }

  private func moveCursor(by delta: CGVector, over elapsed: TimeInterval) {
    let frame = target.placement.frame
    guard frame.width > 0, frame.height > 0 else { return }
    let gain = PointerAcceleration.gain(for: delta, over: elapsed)
    let cursor = target.cursor
    target.moveCursor(
      to: CGPoint(
        x: cursor.x + delta.dx * gain / frame.width,
        y: cursor.y + delta.dy * gain / frame.height))
  }

  private func tap(at time: TimeInterval) {
    lastTapAt = time
    pointer.press(.left, at: target.cursor)
    releaseTimer.start(after: Self.clickLength) { [weak self] in self?.letGoOfButton() }
  }

  private func tapAgain(at time: TimeInterval) {
    letGoOfButton()
    tap(at: time)
  }

  private func letGoOfButton() {
    releaseTimer.cancel()
    pointer.release(.left, at: target.cursor)
  }
}

enum PointerAcceleration {
  static let slowGain = 0.8
  static let fastGain = 2.6
  private static let slowSpeed = 60.0
  private static let fastSpeed = 1100.0
  private static let shortestStep: TimeInterval = 1.0 / 240

  static func gain(for delta: CGVector, over elapsed: TimeInterval) -> Double {
    let speed = hypot(delta.dx, delta.dy) / max(elapsed, shortestStep)
    let along = min(max((speed - slowSpeed) / (fastSpeed - slowSpeed), 0), 1)
    return slowGain + (fastGain - slowGain) * along
  }
}
