import SwiftUI

enum Corner {
  static let card: CGFloat = 24
  static let field: CGFloat = 16
}

nonisolated struct BrandMark: Shape {
  private static let cells = 16.0
  private static let outline: [(Double, Double)] = [
    (2, 2), (14, 2), (14, 3), (15, 3), (15, 13), (14, 13), (14, 14), (9, 14), (9, 11), (11, 11),
    (11, 10), (10, 10), (10, 9), (9, 9), (9, 8), (8, 8), (8, 7), (7, 7), (7, 6), (6, 6), (6, 5),
    (5, 5), (5, 4), (4, 4), (4, 11), (5, 11), (5, 14), (2, 14), (2, 13), (1, 13), (1, 3), (2, 3),
  ]

  func path(in rect: CGRect) -> Path {
    let cell = min(rect.width, rect.height) / Self.cells
    return Path { path in
      path.addLines(
        Self.outline.map { CGPoint(x: rect.minX + $0.0 * cell, y: rect.minY + $0.1 * cell) })
      path.closeSubpath()
    }
  }
}
