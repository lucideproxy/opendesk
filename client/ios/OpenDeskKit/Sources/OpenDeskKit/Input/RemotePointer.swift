import CoreGraphics

@MainActor
public final class RemotePointer {
  public private(set) var position: CGPoint?
  private let output: any RemoteInput
  private var sequence: UInt32 = 0
  private var held: Set<MouseButton> = []

  public init(output: any RemoteInput) {
    self.output = output
  }

  public var isHolding: Bool { !held.isEmpty }

  public func move(to fraction: CGPoint) {
    let target = fraction.insidePicture
    position = target
    sequence &+= 1
    output.send(.absolute(sequence: sequence, target.displayPoint))
  }

  public func assume(_ fraction: CGPoint) {
    position = fraction.insidePicture
  }

  public func press(_ button: MouseButton, at fraction: CGPoint) {
    guard fraction.isInsidePicture, held.insert(button).inserted else { return }
    position = fraction
    output.send(.button(button, isDown: true, at: fraction.displayPoint))
  }

  public func release(_ button: MouseButton, at fraction: CGPoint) {
    guard held.remove(button) != nil else { return }
    let target = fraction.insidePicture
    position = target
    output.send(.button(button, isDown: false, at: target.displayPoint))
  }

  public func click(_ button: MouseButton, at fraction: CGPoint) {
    press(button, at: fraction)
    release(button, at: fraction)
  }

  public func releaseAll() {
    guard let position else { return }
    for button in MouseButton.allCases { release(button, at: position) }
  }

  public func forgetHeld() {
    held.removeAll()
  }
}

extension CGPoint {
  var isInsidePicture: Bool { (0...1).contains(x) && (0...1).contains(y) }

  var insidePicture: CGPoint { CGPoint(x: min(max(x, 0), 1), y: min(max(y, 0), 1)) }

  var displayPoint: DisplayPoint { DisplayPoint(fractionX: x, fractionY: y) }
}
