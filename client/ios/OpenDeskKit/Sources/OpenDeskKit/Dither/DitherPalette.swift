import CoreGraphics
import Foundation

public struct DitherPalette: Equatable, Sendable {
  static let levels = 8

  public static let awake = DitherPalette([
    0x190B4C, 0x2C1589, 0x4421C9, 0x5F3BF5, 0x7C5CFF, 0xC6B6FF, 0xF3EFFF,
  ])
  public static let asleep = awake.drained(to: 0.4)

  private let pixels: [UInt32]

  init(_ colors: [UInt32]) {
    pixels = [0] + colors.map(Self.opaque)
  }

  private init(pixels: [UInt32]) {
    self.pixels = pixels
  }

  public func over(_ backdrop: UInt32) -> DitherPalette {
    DitherPalette(pixels: [Self.opaque(backdrop)] + pixels.dropFirst())
  }

  private static func opaque(_ color: UInt32) -> UInt32 {
    0xFF00_0000 | (color & 0xFF) << 16 | color & 0xFF00 | color >> 16 & 0xFF
  }

  private func drained(to brightness: Double) -> DitherPalette {
    DitherPalette(
      pixels: pixels.map { pixel in
        guard pixel != 0 else { return 0 }
        let (red, green, blue) = (pixel & 0xFF, pixel >> 8 & 0xFF, pixel >> 16 & 0xFF)
        let light = 0.2126 * Double(red) + 0.7152 * Double(green) + 0.0722 * Double(blue)
        let gray = UInt32(roundHalfUp(light * brightness))
        return 0xFF00_0000 | gray << 16 | gray << 8 | gray
      })
  }

  func pixel(for level: UInt8) -> UInt32 { pixels[Int(level)].littleEndian }

  func image(of pixels: [UInt32], columns: Int) -> CGImage? {
    let data = pixels.withUnsafeBytes { Data($0) }
    guard let provider = CGDataProvider(data: data as CFData),
      let space = CGColorSpace(name: CGColorSpace.sRGB)
    else { return nil }
    return CGImage(
      width: columns, height: pixels.count / columns, bitsPerComponent: 8, bitsPerPixel: 32,
      bytesPerRow: columns * 4, space: space,
      bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
      provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent)
  }
}
