import OpenDeskKit
import SwiftUI

struct RemoteSurface: UIViewRepresentable {
  let viewer: Viewer
  let keyRowRoom: CGFloat
  @Binding var isTyping: Bool

  func makeUIView(context: Context) -> RemoteSurfaceView {
    RemoteSurfaceView(viewer: viewer)
  }

  func updateUIView(_ view: RemoteSurfaceView, context: Context) {
    view.pictureSize = viewer.screen.pictureSize ?? .zero
    view.keyRowRoom = keyRowRoom
    view.onTypingEnded = { isTyping = false }
    view.setTyping(isTyping && viewer.session.state.isConnected)
  }

  static func dismantleUIView(_ view: RemoteSurfaceView, coordinator: ()) {
    view.setTyping(false)
    view.resignFirstResponder()
  }
}
