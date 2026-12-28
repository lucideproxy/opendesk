import CoreGraphics
import Foundation

@MainActor
public protocol FrameTicker: AnyObject {
  func start(_ onFrame: @escaping @MainActor (TimeInterval) -> Void)
  func stop()
}

@MainActor
final class Glide {
  private struct Movement {
    let delta: CGVector
    let time: TimeInterval
  }

  private static let recent: TimeInterval = 0.1
  private static let slowdown: TimeInterval = 0.325
  private static let longestStep: TimeInterval = 0.05
  private static let slowestSpeed = 50.0

  private let ticker: any FrameTicker
  private let move: (CGVector) -> Void
  private var movements: [Movement] = []
  private(set) var isGliding = false

  init(ticker: any FrameTicker, move: @escaping (CGVector) -> Void) {
    self.ticker = ticker
    self.move = move
  }

  func follow(_ delta: CGVector, at time: TimeInterval) {
    keepRecent(at: time)
    movements.append(Movement(delta: delta, time: time))
    move(delta)
  }

  func letGo(at time: TimeInterval) {
    keepRecent(at: time)
    let speed = movements.reduce(CGVector.zero) { total, movement in
      CGVector(
        dx: total.dx + movement.delta.dx / Self.recent,
        dy: total.dy + movement.delta.dy / Self.recent)
    }
    movements.removeAll()
    coast(at: speed, since: time)
  }

  @discardableResult
  func stop() -> Bool {
    movements.removeAll()
    guard isGliding else { return false }
    isGliding = false
    ticker.stop()
    return true
  }

  private func keepRecent(at time: TimeInterval) {
    movements.removeAll { time - $0.time >= Self.recent }
  }

  private func coast(at initialSpeed: CGVector, since start: TimeInterval) {
    guard hypot(initialSpeed.dx, initialSpeed.dy) >= Self.slowestSpeed else { return }
    var speed = initialSpeed
    var last = start
    isGliding = true
    ticker.start { [weak self] now in
      guard let self else { return }
      let elapsed = min(max(now - last, 0), Self.longestStep)
      let kept = exp(-elapsed / Self.slowdown)
      let reach = Self.slowdown * (1 - kept)
      last = now
      move(CGVector(dx: speed.dx * reach, dy: speed.dy * reach))
      speed = CGVector(dx: speed.dx * kept, dy: speed.dy * kept)
      if hypot(speed.dx, speed.dy) < Self.slowestSpeed { stop() }
    }
  }
}
