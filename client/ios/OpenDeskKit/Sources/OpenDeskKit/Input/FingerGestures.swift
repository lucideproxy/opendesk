import CoreGraphics
import Foundation

public struct Finger: Equatable, Sendable {
  public let id: Int
  public let position: CGPoint

  public init(id: Int, position: CGPoint) {
    self.id = id
    self.position = position
  }
}

@MainActor
protocol FingerGestures: AnyObject {
  func touch(_ finger: Finger, at time: TimeInterval)
  func slide(_ finger: Finger, at time: TimeInterval)
  func lift(_ finger: Finger, at time: TimeInterval)
  func stopGliding()
  func cancel()
}

@MainActor
protocol GestureTarget: AnyObject {
  var placement: PicturePlacement { get }
  var cursor: CGPoint { get }

  func pinch(from before: FingerPair, to after: FingerPair)
  func pan(by delta: CGVector)
  func moveCursor(to fraction: CGPoint)
  func scroll(by delta: CGVector)
  func confirmHold()
}

struct Fingers {
  private var positions: [(id: Int, at: CGPoint)] = []

  var count: Int { positions.count }
  var isEmpty: Bool { positions.isEmpty }

  var pair: FingerPair? {
    positions.count == 2 ? FingerPair(positions[0].at, positions[1].at) : nil
  }

  mutating func place(_ finger: Finger) {
    remove(finger)
    positions.append((finger.id, finger.position))
  }

  mutating func move(_ finger: Finger) -> CGPoint? {
    guard let index = positions.firstIndex(where: { $0.id == finger.id }) else { return nil }
    let previous = positions[index].at
    positions[index].at = finger.position
    return previous
  }

  @discardableResult
  mutating func remove(_ finger: Finger) -> Bool {
    let count = positions.count
    positions.removeAll { $0.id == finger.id }
    return positions.count < count
  }

  mutating func removeAll() {
    positions.removeAll()
  }
}
