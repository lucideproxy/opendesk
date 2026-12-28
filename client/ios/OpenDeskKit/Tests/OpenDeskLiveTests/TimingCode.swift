import CoreVideo
import Foundation

struct TimingCode: Equatable {
  static let cells = 72

  let frame: UInt32
  let capturedAt: UInt32

  init?(bits: [Bool]) {
    guard bits.count == Self.cells else { return nil }
    var bytes = [UInt8](repeating: 0, count: Self.cells / 8)
    for (index, bit) in bits.enumerated() where bit { bytes[index / 8] |= 1 << (index % 8) }
    guard bytes.reduce(0, ^) == 0 else { return nil }
    func number(at start: Int) -> UInt32 {
      bytes[start..<start + 4].reversed().reduce(0) { $0 << 8 | UInt32($1) }
    }
    frame = number(at: 0)
    capturedAt = number(at: 4)
  }

  init?(_ pixels: CVPixelBuffer) {
    CVPixelBufferLockBaseAddress(pixels, .readOnly)
    defer { CVPixelBufferUnlockBaseAddress(pixels, .readOnly) }
    guard let base = CVPixelBufferGetBaseAddressOfPlane(pixels, 0) else { return nil }
    let stride = CVPixelBufferGetBytesPerRowOfPlane(pixels, 0)
    let cell = CVPixelBufferGetWidth(pixels) / 80
    let row = base.advanced(by: cell / 2 * stride).assumingMemoryBound(to: UInt8.self)
    self.init(bits: (0..<Self.cells).map { row[$0 * cell + cell / 2] > 127 })
  }

  func age(at now: Date) -> Double {
    let clock = UInt32(truncatingIfNeeded: Int64(now.timeIntervalSince1970 * 1000))
    return Double(clock &- capturedAt)
  }
}
