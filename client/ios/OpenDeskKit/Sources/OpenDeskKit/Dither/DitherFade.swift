public struct DitherFade: Equatable, Sendable {
  public enum Side: Sendable {
    case bottom, trailing
  }

  public let side: Side
  public let cells: Int

  public init(_ side: Side, cells: Int) {
    self.side = side
    self.cells = max(cells, 1)
  }

  func strength(column: Int, row: Int, columns: Int, rows: Int) -> Double {
    let remaining = side == .bottom ? rows - row : columns - column
    return max(0, 1 - (Double(remaining) - 0.5) / Double(cells))
  }
}
