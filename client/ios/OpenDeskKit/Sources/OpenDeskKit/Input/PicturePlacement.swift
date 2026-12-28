import CoreGraphics

public struct PicturePlacement: Equatable, Sendable {
  public static let largestScale: CGFloat = 6

  public private(set) var frame: CGRect = .zero
  public private(set) var scale: CGFloat = 1
  public private(set) var room: CGRect = .zero
  private var picture: CGSize = .zero
  private var restingRoom: CGRect = .zero

  public init() {}

  public var isEmpty: Bool { frame.isEmpty }

  private var fitted: CGSize {
    guard picture.width > 0, picture.height > 0 else { return .zero }
    let fit = min(restingRoom.width / picture.width, restingRoom.height / picture.height)
    return CGSize(width: picture.width * fit, height: picture.height * fit)
  }

  public mutating func fit(_ picture: CGSize, into restingRoom: CGRect, visible room: CGRect) {
    let center = isEmpty ? CGPoint(x: 0.5, y: 0.5) : fraction(at: self.room.center)
    self.picture = picture
    self.restingRoom = restingRoom
    self.room = room
    place(center, at: room.center)
  }

  public mutating func pinch(from before: FingerPair, to after: FingerPair) {
    guard !isEmpty else { return }
    let anchor = fraction(at: before.middle)
    scale = min(max(scale * after.span / before.span, 1), Self.largestScale)
    place(anchor, at: after.middle)
  }

  public mutating func pan(by delta: CGVector) {
    guard !isEmpty else { return }
    let center = room.center
    place(fraction(at: center), at: CGPoint(x: center.x + delta.dx, y: center.y + delta.dy))
  }

  public mutating func resetScale() {
    let center = fraction(at: room.center)
    scale = 1
    place(center, at: room.center)
  }

  public mutating func reveal(_ fraction: CGPoint, margin: CGFloat) {
    guard !isEmpty else { return }
    let point = point(at: fraction)
    let inner = room.insetBy(
      dx: min(margin, room.width / 3), dy: min(margin, room.height / 3))
    let held = CGPoint(
      x: min(max(point.x, inner.minX), inner.maxX), y: min(max(point.y, inner.minY), inner.maxY))
    if held != point { place(fraction, at: held) }
  }

  public func fraction(at point: CGPoint) -> CGPoint {
    guard !isEmpty else { return CGPoint(x: 0.5, y: 0.5) }
    return CGPoint(
      x: (point.x - frame.minX) / frame.width, y: (point.y - frame.minY) / frame.height)
  }

  public func point(at fraction: CGPoint) -> CGPoint {
    CGPoint(
      x: frame.minX + fraction.x * frame.width, y: frame.minY + fraction.y * frame.height)
  }

  private mutating func place(_ fraction: CGPoint, at point: CGPoint) {
    let size = CGSize(width: fitted.width * scale, height: fitted.height * scale)
    frame = CGRect(
      x: Self.keepInView(
        point.x - fraction.x * size.width, length: size.width, from: room.minX, room: room.width),
      y: Self.keepInView(
        point.y - fraction.y * size.height, length: size.height, from: room.minY,
        room: room.height),
      width: size.width, height: size.height)
  }

  private static func keepInView(
    _ origin: CGFloat, length: CGFloat, from start: CGFloat, room: CGFloat
  ) -> CGFloat {
    if length <= room { return start + (room - length) / 2 }
    return min(max(origin, start + room - length), start)
  }
}

public struct FingerPair: Equatable, Sendable {
  public let first: CGPoint
  public let second: CGPoint

  public init(_ first: CGPoint, _ second: CGPoint) {
    self.first = first
    self.second = second
  }

  var middle: CGPoint {
    CGPoint(x: (first.x + second.x) / 2, y: (first.y + second.y) / 2)
  }

  var span: CGFloat { max(first.distance(to: second), 1) }
}

extension CGRect {
  var center: CGPoint { CGPoint(x: midX, y: midY) }
}

extension CGPoint {
  func distance(to other: CGPoint) -> CGFloat { hypot(x - other.x, y - other.y) }

  static func - (left: CGPoint, right: CGPoint) -> CGVector {
    CGVector(dx: left.x - right.x, dy: left.y - right.y)
  }
}
