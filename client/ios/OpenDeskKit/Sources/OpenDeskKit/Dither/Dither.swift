import CoreGraphics
import Foundation

public enum DitherScene: Hashable, Sendable {
  case desk, doorway, horizon, pointer
}

struct SceneStage: Sendable {
  let columns: Int
  let rows: Int
  let focus: Double

  var width: Double { Double(columns) }
  var height: Double { Double(rows) }
}

protocol ScenePainter: Sendable {
  init(_ stage: SceneStage, random: inout DitherRandom)
  func paint(at seconds: Double) -> LightField
}

extension DitherScene {
  fileprivate func painter(_ stage: SceneStage, seed: String) -> any ScenePainter {
    var random = DitherRandom(seed: seed)
    return switch self {
    case .desk: DeskScene(stage, random: &random)
    case .doorway: DoorwayScene(stage, random: &random)
    case .horizon: HorizonScene(stage, random: &random)
    case .pointer: PointerScene(stage, random: &random)
    }
  }
}

public struct Dither: Sendable {
  public static let framesPerSecond = 14.0
  public static let stillSeconds = 5.0

  private static let side = 8
  private static let thresholds = buildThresholds()

  public let columns: Int
  public let rows: Int
  private let painter: any ScenePainter

  public init(_ scene: DitherScene, seed: String, columns: Int, rows: Int, focus: Double = 0.5) {
    self.columns = max(columns, 1)
    self.rows = max(rows, 1)
    painter = scene.painter(
      SceneStage(columns: self.columns, rows: self.rows, focus: focus), seed: seed)
  }

  public func levels(at seconds: Double) -> [UInt8] {
    let top = Double(DitherPalette.levels - 1)
    return painter.paint(at: seconds).light.enumerated().map { index, light in
      let scaled = min(1, max(0, Double(light))) * top
      let level = scaled.rounded(.down)
      let (row, column) = index.quotientAndRemainder(dividingBy: columns)
      let threshold = Self.threshold(column: column, row: row)
      return UInt8(scaled - level > threshold ? level + 1 : level)
    }
  }

  public func image(
    at seconds: Double, in palette: DitherPalette, dissolved: Double = 0, fade: DitherFade? = nil
  ) -> CGImage? {
    var pixels = levels(at: seconds).map(palette.pixel)
    if dissolved > 0 || fade != nil {
      for index in pixels.indices {
        let (row, column) = index.quotientAndRemainder(dividingBy: columns)
        let faded = fade?.strength(column: column, row: row, columns: columns, rows: rows) ?? 0
        if Self.threshold(column: column, row: row) < max(dissolved, faded) { pixels[index] = 0 }
      }
    }
    return palette.image(of: pixels, columns: columns)
  }

  public static func threshold(column: Int, row: Int) -> Double {
    thresholds[(row % side) * side + column % side]
  }

  private static func buildThresholds() -> [Double] {
    let quadrants = [0, 2, 3, 1]
    var ranks = [0]
    for half in [1, 2, 4] {
      ranks = (0..<half * half * 4).map { index in
        let (y, x) = index.quotientAndRemainder(dividingBy: half * 2)
        let quadrant = quadrants[(y >= half ? 2 : 0) + (x >= half ? 1 : 0)]
        return ranks[(y % half) * half + x % half] * 4 + quadrant
      }
    }
    return ranks.map { (Double($0) + 0.5) / Double(side * side) }
  }
}
