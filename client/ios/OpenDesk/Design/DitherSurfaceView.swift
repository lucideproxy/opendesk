import OpenDeskKit
import UIKit

final class DitherSurfaceView: UIView {
  private struct Grid: Equatable {
    var columns = 0
    var rows = 0
    var cell: CGFloat = 0
  }

  private static let dissolveSeconds = 0.45
  private static let fadeDepth: CGFloat = 72

  var onDissolved: () -> Void = {}
  var look: DitherLook {
    didSet { if look != oldValue { draw(startingOver: !look.differsOnlyInMotion(from: oldValue)) } }
  }

  private let picture = CALayer()
  private var grid = Grid()
  private var seconds = Dither.stillSeconds
  private var drawing: Task<Void, Never>?

  init(look: DitherLook) {
    self.look = look
    super.init(frame: .zero)
    clipsToBounds = true
    isUserInteractionEnabled = false
    picture.magnificationFilter = .nearest
    picture.actions = ["contents": NSNull(), "bounds": NSNull(), "position": NSNull()]
    layer.addSublayer(picture)
  }

  required init?(coder: NSCoder) { nil }

  override func layoutSubviews() {
    super.layoutSubviews()
    let scale = max(traitCollection.displayScale, 1)
    let cell = max((look.cell * scale).rounded(), 1) / scale
    let fitted = Grid(
      columns: Int((bounds.width / cell).rounded(.up)),
      rows: Int((bounds.height / cell).rounded(.up)), cell: cell)
    guard fitted != grid else { return }
    grid = fitted
    draw(startingOver: false)
  }

  override func didMoveToWindow() {
    super.didMoveToWindow()
    if window == nil { drawing?.cancel() } else { draw(startingOver: false) }
  }

  private func draw(startingOver: Bool) {
    drawing?.cancel()
    if startingOver { seconds = Dither.stillSeconds }
    guard window != nil, grid.columns > 0, grid.rows > 0 else { return }
    let (look, grid) = (look, grid)
    drawing = Task { [weak self] in
      let dither = Dither(
        look.scene, seed: look.seed, columns: grid.columns, rows: grid.rows, focus: look.focus)
      if look.isDissolved {
        await self?.dissolve(dither, look, grid)
      } else {
        await self?.play(dither, look, grid)
      }
    }
  }

  private func play(_ dither: Dither, _ look: DitherLook, _ grid: Grid) async {
    let pause = Duration.seconds(1 / Dither.framesPerSecond)
    repeat {
      let next = ContinuousClock.now + pause
      let image = await dither.render(
        at: seconds, in: look.palette, dissolved: 0, fade: fade(look, on: grid))
      guard !Task.isCancelled else { return }
      show(image, on: grid)
      try? await Task.sleep(until: next)
      seconds += 1 / Dither.framesPerSecond
    } while look.isMoving && !Task.isCancelled
  }

  private func dissolve(_ dither: Dither, _ look: DitherLook, _ grid: Grid) async {
    let start = ContinuousClock.now
    var gone = 0.0
    while gone < 1 {
      gone = min((ContinuousClock.now - start) / .seconds(Self.dissolveSeconds), 1)
      let image = await dither.render(
        at: seconds, in: look.palette, dissolved: gone, fade: fade(look, on: grid))
      guard !Task.isCancelled else { return }
      show(image, on: grid)
      try? await Task.sleep(for: .milliseconds(16))
    }
    if !Task.isCancelled { onDissolved() }
  }

  private func fade(_ look: DitherLook, on grid: Grid) -> DitherFade? {
    look.fade.map { DitherFade($0, cells: Int(Self.fadeDepth / grid.cell)) }
  }

  private func show(_ image: CGImage?, on grid: Grid) {
    picture.contents = image
    picture.frame = CGRect(
      x: 0, y: 0, width: CGFloat(grid.columns) * grid.cell, height: CGFloat(grid.rows) * grid.cell)
  }
}

extension DitherLook {
  fileprivate func differsOnlyInMotion(from other: DitherLook) -> Bool {
    var same = other
    same.isMoving = isMoving
    same.isDissolved = isDissolved
    return same == self
  }
}

extension Dither {
  @concurrent
  nonisolated fileprivate func render(
    at seconds: Double, in palette: DitherPalette, dissolved: Double, fade: DitherFade?
  ) async -> CGImage? {
    image(at: seconds, in: palette, dissolved: dissolved, fade: fade)
  }
}
