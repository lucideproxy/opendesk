import Foundation

struct PointerScene: ScenePainter {
  private static let crossingSeconds = 14.0
  private static let echoes = 5

  private let stage: SceneStage
  private let unit: Double
  private let height: Double
  private let phase: Double
  private let climb: Double
  private let backdrop: LightField

  init(_ stage: SceneStage, random: inout DitherRandom) {
    self.stage = stage
    let unit = min(stage.height / 100, stage.width / 110)
    self.unit = unit
    height = 38 * unit
    let phase = random.next() * .pi * 2
    self.phase = phase
    climb = random.pick(-1, 1) * random.between(10, 17) * unit
    let swell = random.between(0.8, 1.2)
    var field = LightField(columns: stage.columns, rows: stage.rows)
    field.shade { x, y, _ in
      let u = x / unit / 26
      let v = y / unit / 15
      let wave =
        sin(u * swell + sin(v * 0.7 + phase) * 1.4)
        + sin(v * 1.3 + sin(u * 0.6 - phase) * 1.8)
        + sin((u + v) * 0.8 + phase * 2)
      let ridge = 1 - abs(wave) / 3
      return 0.26 * pow(ridge, 5) * (0.35 + 0.65 * y / stage.height)
    }
    backdrop = field
  }

  func paint(at seconds: Double) -> LightField {
    let cycle = (seconds / Self.crossingSeconds).truncatingRemainder(dividingBy: 2)
    let progress = cycle < 1 ? cycle : 2 - cycle
    let step: Double = cycle < 1 ? 1 : -1
    let now = position(at: progress)
    let heart = SIMD2(now.x + height * 0.25, now.y + height * 0.45)
    var field = backdrop
    field.shade { x, y, light in
      let lamp = exp(-hypot(x - heart.x, y - heart.y) / unit / 24)
      return light * (0.55 + 3 * lamp) + 0.14 * lamp
    }
    for echo in stride(from: Self.echoes, to: 0, by: -1) {
      let past = position(at: min(1, max(0, progress - step * Double(echo) * 0.062)))
      let glow = 0.62 * pow(1 - Double(echo) / Double(Self.echoes + 1), 1.3)
      field.shade(outline(around: past)) { $0 * 0.2 }
      field.shade(.pointer(x: past.x, y: past.y, height: height)) { _ in glow }
    }
    field.shade(outline(around: now)) { _ in 0.02 }
    field.shade(.pointer(x: now.x, y: now.y, height: height)) { _ in 1 }
    return field
  }

  private func outline(around position: SIMD2<Double>) -> Polygon {
    let rim = 1.8 * unit
    return .pointer(
      x: position.x - rim, y: position.y - rim * 1.9, height: height + rim * 3.4)
  }

  private func position(at progress: Double) -> SIMD2<Double> {
    let across = smooth(progress) - 0.5
    return SIMD2(
      stage.width * stage.focus + across * min(stage.width * 0.8, 230 * unit) - height * 0.3,
      stage.height * 0.5 - height * 0.5 + sin(across * .pi * 2 + phase) * climb)
  }
}
