import OpenDeskKit
import SwiftUI

struct DitherLook: Equatable {
  var scene: DitherScene
  var seed = "opendesk"
  var isAwake = true
  var isMoving = true
  var fade: DitherFade.Side?
  var isDissolved = false
  var cell: CGFloat = 3
  var focus = 0.5

  static let backdrop: UInt32 = 0x08070C

  var palette: DitherPalette {
    (isAwake ? DitherPalette.awake : .asleep).over(Self.backdrop)
  }

  func fading(_ side: DitherFade.Side) -> DitherLook {
    var look = self
    look.fade = side
    return look
  }
}

struct DitherView: View {
  let look: DitherLook
  var onDissolved: () -> Void = {}
  @Environment(\.accessibilityReduceMotion) private var isMotionReduced
  @Environment(\.isArtPaused) private var isPaused

  init(_ look: DitherLook, onDissolved: @escaping () -> Void = {}) {
    self.look = look
    self.onDissolved = onDissolved
  }

  private var shown: DitherLook {
    var look = look
    if isMotionReduced || isPaused || !look.isAwake { look.isMoving = false }
    return look
  }

  var body: some View {
    DitherSurface(look: shown, onDissolved: onDissolved)
      .allowsHitTesting(false)
      .accessibilityHidden(true)
  }
}

extension EnvironmentValues {
  @Entry var isArtPaused = false
}

private struct DitherSurface: UIViewRepresentable {
  let look: DitherLook
  let onDissolved: () -> Void

  func makeUIView(context: Context) -> DitherSurfaceView {
    DitherSurfaceView(look: look)
  }

  func updateUIView(_ view: DitherSurfaceView, context: Context) {
    view.onDissolved = onDissolved
    view.look = look
  }
}
