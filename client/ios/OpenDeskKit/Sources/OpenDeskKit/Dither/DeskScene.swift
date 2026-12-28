import Foundation

struct DeskScene: ScenePainter {
  private struct Layout {
    let unit: Double
    let center: Double
    let deskTop: Double
    let line: Double
    let screen: Box

    init(_ stage: SceneStage) {
      unit = min(stage.height / 100, stage.width / 110)
      center = roundHalfUp(stage.width * stage.focus)
      deskTop = roundHalfUp(stage.height * 0.76)
      line = max(1, roundHalfUp(1.2 * unit))
      let half = roundHalfUp(32 * unit)
      screen = Box(
        center - half, roundHalfUp(deskTop - 48 * unit), center + half,
        roundHalfUp(deskTop - 9 * unit))
    }
  }

  private let layout: Layout
  private let room: LightField
  private let chairX: Double
  private let app: Box
  private let linesOfText: [Double]

  init(_ stage: SceneStage, random: inout DitherRandom) {
    let layout = Layout(stage)
    let unit = layout.unit
    self.layout = layout
    room = Self.paintRoom(stage, layout, random: &random)
    chairX = layout.center + random.pick(-1, 1) * random.between(12, 20) * unit
    let left = layout.screen.left + random.between(5, 16) * unit
    let top = layout.screen.top + random.between(7, 10) * unit
    let width = random.between(28, 34) * unit
    let height = random.between(18, 22) * unit
    app = Box(left, top, left + width, top + height)
    linesOfText = [
      random.between(0.35, 0.8), random.between(0.35, 0.8), random.between(0.35, 0.8),
    ]
  }

  func paint(at seconds: Double) -> LightField {
    var field = room
    paintScreen(&field, at: seconds)
    paintPointer(&field, at: seconds)
    paintChair(&field)
    return field
  }

  private func paintScreen(_ field: inout LightField, at seconds: Double) {
    let (unit, screen) = (layout.unit, layout.screen)
    field.shade(screen) { x, y, _ in
      let down = (y - screen.top) / (screen.bottom - screen.top)
      let across = (x - screen.left) / (screen.right - screen.left)
      return 0.5 + 0.16 * sin(across * 3 + down * 2 + seconds * 0.25)
    }
    field.fill(Box(screen.left, screen.top, screen.right, screen.top + 2.4 * unit), 0.9)
    field.fill(app, 0.98)
    field.fill(Box(app.left, app.top, app.right, app.top + 3 * unit), 0.3)
    for (index, length) in linesOfText.enumerated() {
      let top = app.top + (6 + Double(index) * 3.8) * unit
      let left = app.left + 3 * unit
      field.fill(
        Box(
          left, top, left + length * (app.right - app.left - 6 * unit), top + max(1, 1.2 * unit)),
        0.55)
    }
  }

  private func paintPointer(_ field: inout LightField, at seconds: Double) {
    let (unit, screen) = (layout.unit, layout.screen)
    let drift = seconds * 0.45
    let x = layout.center + (6 + 13 * sin(drift)) * unit
    let y = (screen.top + screen.bottom) / 2 + (1 + 9 * sin(drift * 1.7 + 1)) * unit
    field.shade(.pointer(x: x - 1.2 * unit, y: y - 1.8 * unit, height: 16 * unit)) { _ in 0.05 }
    field.shade(.pointer(x: x, y: y, height: 12 * unit)) { _ in 1 }
  }

  private func paintChair(_ field: inout LightField) {
    let (unit, line) = (layout.unit, layout.line)
    let top = layout.deskTop - 7 * unit
    let (half, height, seatTop) = (12 * unit, 17 * unit, field.height - 3 * unit)
    field.shade(Box(chairX - 17 * unit, top, chairX + 17 * unit, field.height)) { x, y, light in
      let across = abs(x + 0.5 - chairX)
      let down = y + 0.5 - top
      let corner = hypot(
        max(0, across - half + 5 * unit), outside(down, 5 * unit, height - 5 * unit))
      if corner <= 5 * unit { return corner > 5 * unit - line && down < 5 * unit ? 0.5 : 0 }
      let isPost = across < 2 * unit && down > height - line
      let isSeat = across < 15 * unit && y >= seatTop
      let isArm = abs(across - 14.5 * unit) < 1.5 * unit && down > height * 0.72
      return isPost || isSeat || isArm ? 0 : light
    }
  }

  private static func paintRoom(
    _ stage: SceneStage, _ layout: Layout, random: inout DitherRandom
  ) -> LightField {
    let (unit, center, deskTop) = (layout.unit, layout.center, layout.deskTop)
    let (line, screen) = (layout.line, layout.screen)
    let windowSide: Double = stage.focus > 0.5 ? -1 : 1
    var room = LightField(columns: stage.columns, rows: stage.rows)
    let window = paintWindow(stage, layout, side: windowSide, random: &random)

    room.shade { x, y, _ in
      if y < deskTop { return 0.004 + 0.42 * exp(-screen.distance(toX: x, y: y) / (20 * unit)) }
      let reach = exp(-outside(x, screen.left, screen.right) / (26 * unit))
      return 0.62 * reach * exp(-(y - deskTop) / (9 * unit))
    }
    if let window { room.shade(window.pane) { x, y, _ in window.view.value(x: x, y: y) } }

    room.fill(Box(center - 3 * unit, screen.bottom, center + 3 * unit, deskTop), 0.12)
    room.fill(Box(center - 11 * unit, deskTop - 2 * unit, center + 11 * unit, deskTop), 0.3)
    room.fill(screen.grown(by: 2 * line), 0.02)

    let mug = center - windowSide * random.between(42, 48) * unit
    let mugTop = deskTop - 6 * unit
    let handle = mug - windowSide * 3.5 * unit
    room.fill(
      Box(handle - 1.5 * unit, mugTop + unit, handle + 1.5 * unit, deskTop - 1.5 * unit), 0.02)
    room.fill(
      Box(handle - 0.5 * unit, mugTop + 2 * unit, handle + 0.5 * unit, deskTop - 2.5 * unit), 0.2)
    room.fill(Box(mug - 2.5 * unit, mugTop, mug + 2.5 * unit, deskTop), 0.02)
    room.fill(Box(mug - 2.5 * unit, mugTop, mug + 2.5 * unit, mugTop + line), 0.6)
    return room
  }

  private static func paintWindow(
    _ stage: SceneStage, _ layout: Layout, side: Double, random: inout DitherRandom
  ) -> (pane: Box, view: LightField)? {
    let (unit, center, line) = (layout.unit, layout.center, layout.line)
    let wallWidth = side > 0 ? stage.width - center : center
    let offset = min(random.between(78, 92) * unit, wallWidth - 26 * unit)
    let middle = center + side * offset
    let top = stage.height * 0.1
    let pane = Box(middle - 20 * unit, top, middle + 20 * unit, top + 46 * unit)
    var night = LightField(columns: stage.columns, rows: stage.rows)
    night.shade { _, y, _ in 0.05 + 0.1 * y / stage.height }
    night.scatterStars(
      Int(roundHalfUp(stage.width * stage.height / 160)), above: pane.bottom, using: &random)
    night.hangMoon(
      x: middle + random.pick(-10, 10) * unit, y: pane.top + 13 * unit, radius: 6 * unit)
    night.shade(pane) { x, y, light in
      let isBar = abs(x - middle) < line || abs(y - (pane.top + pane.bottom) / 2) < line
      let isFrame =
        x < pane.left + line || x > pane.right - line - 1 || y > pane.bottom - line - 1
      return isBar || isFrame ? 0.2 : light
    }
    return offset > 58 * unit ? (pane, night) : nil
  }
}
