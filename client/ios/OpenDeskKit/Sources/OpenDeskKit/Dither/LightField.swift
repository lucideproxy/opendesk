import Foundation

struct Box {
  var left: Double
  var top: Double
  var right: Double
  var bottom: Double

  init(_ left: Double, _ top: Double, _ right: Double, _ bottom: Double) {
    self.left = left
    self.top = top
    self.right = right
    self.bottom = bottom
  }

  func grown(by margin: Double) -> Box {
    Box(left - margin, top - margin, right + margin, bottom + margin)
  }

  func distance(toX x: Double, y: Double) -> Double {
    hypot(outside(x, left, right), outside(y, top, bottom))
  }
}

struct LightField: Sendable {
  let columns: Int
  let rows: Int
  private(set) var light: [Float]

  init(columns: Int, rows: Int) {
    self.columns = columns
    self.rows = rows
    light = Array(repeating: 0, count: columns * rows)
  }

  var width: Double { Double(columns) }
  var height: Double { Double(rows) }

  func value(x: Double, y: Double) -> Double {
    let (column, row) = (Int(x), Int(y))
    guard (0..<columns).contains(column), (0..<rows).contains(row) else { return 0 }
    return Double(light[row * columns + column])
  }

  mutating func shade(_ paint: (_ x: Double, _ y: Double, _ light: Double) -> Double) {
    shade(Box(0, 0, width, height), paint)
  }

  mutating func shade(
    _ box: Box, _ paint: (_ x: Double, _ y: Double, _ light: Double) -> Double
  ) {
    let acrossFrom = max(0, Int(roundHalfUp(box.left)))
    let acrossTo = min(columns, Int(roundHalfUp(box.right)))
    let downFrom = max(0, Int(roundHalfUp(box.top)))
    let downTo = min(rows, Int(roundHalfUp(box.bottom)))
    guard acrossFrom < acrossTo, downFrom < downTo else { return }
    light.withUnsafeMutableBufferPointer { cells in
      for row in downFrom..<downTo {
        for column in acrossFrom..<acrossTo {
          let index = row * columns + column
          cells[index] = Float(paint(Double(column), Double(row), Double(cells[index])))
        }
      }
    }
  }

  mutating func fill(_ box: Box, _ value: Double) {
    shade(box) { _, _, _ in value }
  }

  mutating func dot(_ x: Double, _ y: Double, _ value: Double) {
    let (left, top) = (x.rounded(.down), y.rounded(.down))
    shade(Box(left, top, left + 1, top + 1)) { _, _, light in max(light, value) }
  }

  mutating func shade(_ polygon: Polygon, _ paint: (_ light: Double) -> Double) {
    shade(polygon.bounds) { x, y, light in
      polygon.contains(x: x + 0.5, y: y + 0.5) ? paint(light) : light
    }
  }
}

struct Polygon {
  private let points: [SIMD2<Double>]

  init(_ points: [SIMD2<Double>]) {
    self.points = points
  }

  var bounds: Box {
    let (xs, ys) = (points.map(\.x), points.map(\.y))
    return Box(
      (xs.min() ?? 0).rounded(.down), (ys.min() ?? 0).rounded(.down),
      (xs.max() ?? 0).rounded(.up) + 1, (ys.max() ?? 0).rounded(.up) + 1)
  }

  func contains(x: Double, y: Double) -> Bool {
    guard var last = points.last else { return false }
    var isInside = false
    for next in points {
      let crosses = (next.y > y) != (last.y > y)
      if crosses, x < (last.x - next.x) * (y - next.y) / (last.y - next.y) + next.x {
        isInside.toggle()
      }
      last = next
    }
    return isInside
  }
}

func outside(_ value: Double, _ low: Double, _ high: Double) -> Double {
  max(low - value, 0, value - high)
}

func smooth(_ value: Double) -> Double {
  let held = min(1, max(0, value))
  return held * held * (3 - 2 * held)
}

func roundHalfUp(_ value: Double) -> Double {
  (value + 0.5).rounded(.down)
}
