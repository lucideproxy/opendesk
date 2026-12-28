import CoreGraphics
import CryptoKit
import Foundation
import ImageIO
import Testing

@testable import OpenDeskKit

struct DitherTests {
  private struct Picture: Equatable {
    let width: Int
    let pixels: [UInt8]

    init(_ image: CGImage) throws {
      width = image.width
      let bytesPerRow = image.width * 4
      var pixels = [UInt8](repeating: 0, count: bytesPerRow * image.height)
      let space = try #require(CGColorSpace(name: CGColorSpace.sRGB))
      let context = CGContext(
        data: &pixels, width: image.width, height: image.height, bitsPerComponent: 8,
        bytesPerRow: bytesPerRow, space: space,
        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
      try #require(context).draw(
        image, in: CGRect(x: 0, y: 0, width: image.width, height: image.height))
      self.pixels = pixels
    }

    init(brand name: String) throws {
      let file = Fixtures.repository.appending(path: "brand/\(name).png")
      let source = try #require(CGImageSourceCreateWithURL(file as CFURL, nil))
      try self.init(#require(CGImageSourceCreateImageAtIndex(source, 0, nil)))
    }
  }

  @Test(arguments: [("desk", DitherPalette.awake), ("deskAsleep", .asleep)])
  func theDeskIsPixelForPixelTheBrandsPicture(name: String, palette: DitherPalette) throws {
    let dither = Dither(.desk, seed: "opendesk-window", columns: 140, rows: 48)
    let image = try #require(dither.image(at: Dither.stillSeconds, in: palette))
    #expect(try Picture(image) == Picture(brand: name))
  }

  @Test(arguments: [
    (DitherScene.desk, "e5c069eecbc37703"), (.doorway, "30a710f06ef48695"),
    (.horizon, "e56b23879d62b3ca"), (.pointer, "99e9b4f841cba9a3"),
  ])
  func everySceneIsTheOneTheDashboardDraws(scene: DitherScene, digest: String) {
    let levels = Dither(scene, seed: "opendesk", columns: 110, rows: 70).levels(at: 5)
    let hash = SHA256.hash(data: Data(levels)).map { String(format: "%02x", $0) }.joined()
    #expect(hash.hasPrefix(digest))
  }

  @Test(arguments: [DitherScene.desk, .doorway, .horizon, .pointer])
  func aSceneDependsOnlyOnItsSeedAndTime(scene: DitherScene) {
    func levels(_ seed: String, at seconds: Double) -> [UInt8] {
      let dither = Dither(scene, seed: seed, columns: 90, rows: 60)
      _ = dither.levels(at: 1)
      return dither.levels(at: seconds)
    }
    #expect(levels("a", at: 5) == levels("a", at: 5))
    #expect(levels("a", at: 5) != levels("b", at: 5))
    #expect(levels("a", at: 5) != levels("a", at: 9))
  }

  @Test(arguments: [DitherScene.desk, .doorway, .horizon, .pointer])
  func anySizeCanBePainted(scene: DitherScene) {
    for (columns, rows) in [(0, 0), (1, 1), (3, 200), (200, 3), (40, 25)] {
      let dither = Dither(scene, seed: "a", columns: columns, rows: rows)
      #expect(dither.levels(at: 100).count == max(columns, 1) * max(rows, 1))
    }
  }

  @Test func aDissolvingSceneLosesItsCellsLittleByLittle() throws {
    let dither = Dither(.doorway, seed: "a", columns: 64, rows: 64)
    let opaque = DitherPalette.awake.over(0x000000)
    func visible(_ dissolved: Double) throws -> Int {
      let image = try #require(dither.image(at: 5, in: opaque, dissolved: dissolved))
      let data = try #require(image.dataProvider?.data as Data?)
      return stride(from: 3, to: data.count, by: 4).count { data[$0] == 255 }
    }
    #expect(try visible(0) == 64 * 64)
    #expect(try visible(0.5) == 64 * 32)
    #expect(try visible(1) == 0)
  }

  @Test func aFadingEdgeThinsOutTowardsTheEnd() throws {
    let dither = Dither(.doorway, seed: "a", columns: 64, rows: 64)
    let image = try #require(
      dither.image(
        at: 5, in: DitherPalette.awake.over(0x000000), fade: DitherFade(.bottom, cells: 16)))
    let data = try #require(image.dataProvider?.data as Data?)
    let filled = (0..<64).map { row in
      (0..<64).count { data[(row * 64 + $0) * 4 + 3] == 255 }
    }
    #expect(filled.prefix(48).allSatisfy { $0 == 64 })
    #expect(filled[48..<56].reduce(0, +) > 2 * filled[56..<64].reduce(0, +))
    let fewestAnUnevenRowCanKeep = 64 / 8
    #expect(filled[63] <= fewestAnUnevenRowCanKeep)
  }

  @Test func thresholdsSpreadEvenly() {
    let thresholds = (0..<64).map { Dither.threshold(column: $0 % 8, row: $0 / 8) }
    #expect(Set(thresholds).count == 64)
    #expect(thresholds.allSatisfy { 0 < $0 && $0 < 1 })
    #expect(Dither.threshold(column: 9, row: 17) == Dither.threshold(column: 1, row: 1))
  }
}
