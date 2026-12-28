import Foundation

struct HorizonScene: ScenePainter {
  private struct Hill {
    let width: Double
    let height: Double
    let phase: Double
  }

  private let unit: Double
  private let shore: Double
  private let phase: Double
  private let screen: Box
  private let above: LightField

  init(_ stage: SceneStage, random: inout DitherRandom) {
    let unit = min(stage.height / 100, stage.width / 100)
    let center = stage.width * stage.focus
    let shore = roundHalfUp(stage.height * 0.62)
    let half = 27 * unit
    let screen = Box(center - half, shore - 37 * unit, center + half, shore - 3 * unit)
    self.unit = unit
    self.shore = shore
    self.screen = screen
    phase = random.next() * 10
    var above = LightField(columns: stage.columns, rows: stage.rows)
    above.shade { x, y, _ in
      let haze = 0.16 * exp(-(shore - y) / (12 * unit))
      return 0.002 + haze + 0.4 * exp(-screen.distance(toX: x, y: y) / (15 * unit))
    }
    above.scatterStars(
      Int(roundHalfUp(stage.width * shore / 210)), above: shore - 10 * unit, using: &random)
    Self.raiseHills(&above, unit: unit, shore: shore, clearing: screen, random: &random)
    let bezel = max(1, 1.6 * unit)
    above.fill(
      Box(screen.left - bezel, screen.top - bezel, screen.right + bezel, shore), 0.02)
    above.shade(screen) { _, y, _ in
      0.98 - 0.3 * (y - screen.top) / (screen.bottom - screen.top)
    }
    let left = center + random.between(-13, -5) * unit
    let top = screen.top + 9 * unit
    above.fill(Box(left, top, left + 20 * unit, top + 15 * unit), 0.42)
    above.fill(Box(left, top, left + 20 * unit, top + 2.6 * unit), 0.12)
    self.above = above
  }

  func paint(at seconds: Double) -> LightField {
    var field = above
    field.shade(Box(0, shore, field.width, field.height)) { x, y, _ in
      let depth = (y - shore) / unit
      let ripple =
        sin(depth * 1.9 - seconds * 1.1 + phase)
        + sin(depth * 0.8 + x / unit / 9 + seconds * 0.6)
      let mirrored = above.value(
        x: roundHalfUp(x + ripple * (0.5 + depth * 0.12) * unit),
        y: roundHalfUp(shore - 1 - (y - shore) * 1.15))
      let gap = sin(depth * 2.6 + sin(x / unit / 13 + seconds * 0.5) * 1.6 - seconds * 0.8)
      return mirrored * (0.8 - depth * 0.011) * (0.62 + 0.38 * gap) + 0.004
    }
    let progress = (seconds * 0.12).truncatingRemainder(dividingBy: 1)
    let sweep = screen.top + progress * (screen.bottom - screen.top)
    field.shade(Box(screen.left, sweep, screen.right, sweep + 2 * unit)) { _, _, light in
      min(1, light + 0.16)
    }
    return field
  }

  private static func raiseHills(
    _ field: inout LightField, unit: Double, shore: Double, clearing: Box,
    random: inout DitherRandom
  ) {
    var hills: [Hill] = []
    for _ in 0..<3 {
      hills.append(
        Hill(
          width: random.between(14, 34) * unit, height: random.between(2, 5) * unit,
          phase: random.next() * 7))
    }
    field.shade(Box(0, shore - 12 * unit, field.width, shore)) { x, y, light in
      let rise = hills.reduce(0) { sum, hill in
        sum + hill.height * (0.5 + 0.5 * sin(x / hill.width + hill.phase))
      }
      let open = min(1, outside(x, clearing.left, clearing.right) / (24 * unit))
      return shore - y < rise * open ? 0.02 : light
    }
  }
}
