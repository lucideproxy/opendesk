import Foundation

struct DoorwayScene: ScenePainter {
  private struct Mote {
    let x: Double
    let y: Double
    let speed: Double
    let phase: Double
  }

  private static let moteCount = 34

  private let unit: Double
  private let center: Double
  private let floor: Double
  private let lean: Double
  private let room: LightField
  private let motes: [Mote]

  init(_ stage: SceneStage, random: inout DitherRandom) {
    unit = min(stage.height / 100, stage.width / 90)
    center = roundHalfUp(stage.width * stage.focus)
    floor = roundHalfUp(stage.height * 0.66)
    lean = random.pick(-1, 1) * random.between(0.25, 0.5)
    room = Self.paintRoom(stage, unit: unit, center: center, floor: floor, lean: lean)
    var motes: [Mote] = []
    for _ in 0..<Self.moteCount {
      motes.append(
        Mote(
          x: random.between(-1, 1), y: random.next(), speed: random.between(0.01, 0.035),
          phase: random.next() * .pi * 2))
    }
    self.motes = motes
  }

  func paint(at seconds: Double) -> LightField {
    var field = room
    let height = 25 * unit
    let hover = sin(seconds * 0.9) * 1.2 * unit
    let x = center - height * 0.3 + sin(seconds * 0.35) * 2.5 * unit
    let y = floor - height - 3 * unit + hover
    let shadow = Polygon.pointerPoints(x: 0, y: 0, height: height * 1.5).map { point in
      let fall = height * 1.5 - point.y
      return SIMD2(
        x + point.x * 1.1 + lean * fall, floor + 2 * unit - hover * 0.5 + fall * 0.72)
    }
    field.shade(Polygon(shadow)) { $0 * 0.38 }
    field.shade(.pointer(x: x, y: y, height: height)) { _ in 0.03 }
    for mote in motes {
      let rise = (mote.y + seconds * mote.speed).truncatingRemainder(dividingBy: 1)
      let wander = sin(seconds * 0.4 + mote.phase) * 2
      field.dot(
        center + (mote.x * 34 + wander) * unit, floor + (24 - rise * 74) * unit,
        0.9 * sin(rise * .pi))
    }
    return field
  }

  private static func paintRoom(
    _ stage: SceneStage, unit: Double, center: Double, floor: Double, lean: Double
  ) -> LightField {
    let half = 15 * unit
    let top = roundHalfUp(max(stage.height * 0.06, floor - 58 * unit))
    var room = LightField(columns: stage.columns, rows: stage.rows)
    room.shade { x, y, _ in
      let offset = x + 0.5 - center
      if y < floor {
        let distance = hypot(outside(offset, -half, half), outside(y, top, floor))
        return 0.004 + 0.38 * exp(-distance / (13 * unit))
      }
      let depth = (y - floor) / unit
      let spread = half + depth * 0.62 * unit
      let beyond = outside(offset - lean * (y - floor), -spread, spread)
      return 0.004 + 0.86 * exp(-depth / 34) * exp(-beyond / ((1 + depth * 0.09) * unit))
    }
    room.shade(Box(center - half, top, center + half, floor)) { _, y, _ in
      0.8 + 0.2 * (y - top) / (floor - top)
    }

    let hinge: Double = lean > 0 ? -1 : 1
    let edge = center + hinge * half
    let far = edge + hinge * 13 * unit
    let lip = far + hinge * max(1, unit)
    room.shade(
      Polygon([[edge, top], [far, top - 5 * unit], [far, floor + 7 * unit], [edge, floor]])
    ) { _ in 0.13 }
    room.fill(Box(min(far, lip), top - 5 * unit, max(far, lip), floor + 7 * unit), 0.62)
    return room
  }
}
