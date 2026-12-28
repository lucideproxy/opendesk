import Foundation

public struct DisplayPoint: Hashable, Sendable {
  public static let fullRange = 65_535.0

  public let x: UInt16
  public let y: UInt16

  public init(x: UInt16, y: UInt16) {
    self.x = x
    self.y = y
  }

  public init(fractionX: Double, fractionY: Double) {
    x = Self.units(fractionX)
    y = Self.units(fractionY)
  }

  public var fractionX: Double { Double(x) / Self.fullRange }
  public var fractionY: Double { Double(y) / Self.fullRange }

  private static func units(_ fraction: Double) -> UInt16 {
    UInt16((min(max(fraction, 0), 1) * fullRange).rounded())
  }
}

public enum PointerPacket: Equatable, Sendable {
  case absolute(sequence: UInt32, DisplayPoint)
  case relative(sequence: UInt32, totalX: Int32, totalY: Int32)

  private static let absoluteKind: UInt8 = 1
  private static let relativeKind: UInt8 = 2

  public init?(_ data: Data) {
    let bytes = [UInt8](data)
    func read<Number: FixedWidthInteger>(at start: Int, as type: Number.Type) -> Number {
      let end = start + MemoryLayout<Number>.size
      return bytes[start..<end].reversed().reduce(0) { $0 << 8 | Number(truncatingIfNeeded: $1) }
    }
    switch (bytes.first, bytes.count) {
    case (Self.absoluteKind, 9):
      self = .absolute(
        sequence: read(at: 1, as: UInt32.self),
        DisplayPoint(x: read(at: 5, as: UInt16.self), y: read(at: 7, as: UInt16.self)))
    case (Self.relativeKind, 13):
      self = .relative(
        sequence: read(at: 1, as: UInt32.self),
        totalX: Int32(bitPattern: read(at: 5, as: UInt32.self)),
        totalY: Int32(bitPattern: read(at: 9, as: UInt32.self)))
    default:
      return nil
    }
  }

  public var sequence: UInt32 {
    switch self {
    case .absolute(let sequence, _), .relative(let sequence, _, _): sequence
    }
  }

  public var encoded: Data {
    var data = Data()
    func append(_ number: some FixedWidthInteger) {
      withUnsafeBytes(of: number.littleEndian) { data.append(contentsOf: $0) }
    }
    switch self {
    case .absolute(let sequence, let point):
      append(Self.absoluteKind)
      append(sequence)
      append(point.x)
      append(point.y)
    case .relative(let sequence, let totalX, let totalY):
      append(Self.relativeKind)
      append(sequence)
      append(totalX)
      append(totalY)
    }
    return data
  }

  public static func isNewer(_ sequence: UInt32, than last: UInt32) -> Bool {
    let distance = sequence &- last
    return distance != 0 && distance < 0x8000_0000
  }
}
