import Foundation

extension Polygon {
  private static let pointerOutline: [SIMD2<Double>] = [
    [0, 0], [0, 0.7], [0.1, 0.7], [0.1, 1], [0.5, 1], [0.5, 0.7], [0.7, 0.7],
  ]

  static func pointer(x: Double, y: Double, height: Double) -> Polygon {
    Polygon(pointerPoints(x: x, y: y, height: height))
  }

  static func pointerPoints(x: Double, y: Double, height: Double) -> [SIMD2<Double>] {
    pointerOutline.map { [x + $0.x * height, y + $0.y * height] }
  }
}

extension LightField {
  mutating func scatterStars(_ count: Int, above bottom: Double, using random: inout DitherRandom) {
    for _ in 0..<count {
      let x = random.next() * width
      let y = random.next() * bottom
      dot(x, y, random.between(0.2, 0.85))
    }
  }

  mutating func hangMoon(x: Double, y: Double, radius: Double) {
    shade(Box(x, y, x, y).grown(by: radius * 3)) { column, row, light in
      let distance = hypot(column + 0.5 - x, row + 0.5 - y)
      if distance <= radius {
        let bite = hypot(column + 0.5 - x - radius * 0.55, row + 0.5 - y + radius * 0.25)
        return bite < radius * 0.85 ? max(light, 0.16) : 0.95
      }
      return light + 0.12 * max(0, 1 - (distance - radius) / (radius * 2))
    }
  }
}
