import CoreGraphics
import Foundation

@MainActor
public final class CursorTracker {
  static let mostShapes = 32

  public private(set) var mode = CursorMode.video
  public private(set) var displayWidth: Double?
  public private(set) var reported: CGPoint?
  private var shapes: [CursorShape] = []
  private var lastSequence: UInt32?

  public init() {}

  public var shape: CursorShape? {
    guard case .shape(let id, _) = mode else { return nil }
    return shapes.last { $0.id == id }
  }

  func remember(_ shape: CursorShape) {
    shapes.removeAll { $0.id == shape.id }
    shapes.append(shape)
    if shapes.count > Self.mostShapes { shapes.removeFirst() }
  }

  func show(_ mode: CursorMode) {
    self.mode = mode
    if case .shape(_, let width) = mode { displayWidth = width }
  }

  func follow(_ packet: PointerPacket) -> CGPoint? {
    guard case .absolute(let sequence, let point) = packet else { return nil }
    if let lastSequence, !PointerPacket.isNewer(sequence, than: lastSequence) { return nil }
    lastSequence = sequence
    let position = CGPoint(x: point.fractionX, y: point.fractionY)
    reported = position
    return position
  }
}
