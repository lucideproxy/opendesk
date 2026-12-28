import OpenDeskKit
import SwiftUI

struct LiveScreen: View {
  let viewer: Viewer
  let onLeave: () -> Void
  @Environment(\.scenePhase) private var scenePhase
  @State private var isTyping = false
  @State private var hasSeenPicture = false

  private var state: SessionState { viewer.session.state }
  private var isLive: Bool { state.isConnected && viewer.screen.pictureSize != nil }
  private var ending: Ending? {
    viewer.isPreparing ? nil : Ending(state, problem: viewer.problem, machine: viewer.machine)
  }

  var body: some View {
    ZStack {
      RemoteSurface(viewer: viewer, keyRowRoom: KeyRow.room, isTyping: $isTyping)
        .opacity(state.isReconnecting ? 0.35 : 1)
        .accessibilityHidden(!isLive)
        .ignoresSafeArea()
      if let ending {
        EndedPage(ending: ending, machine: viewer.machine, onRetry: retry, onLeave: onLeave)
          .transition(.opacity)
      } else if state != .closed(.left) {
        if !hasSeenPicture {
          ConnectingCover(machine: viewer.machine, isLeaving: isLive) { hasSeenPicture = true }
        }
        ViewerOverlay(viewer: viewer, isTyping: $isTyping, isLive: isLive, onLeave: leave)
      }
      if scenePhase == .background {
        Color.black.ignoresSafeArea()
      }
    }
    .animation(.smooth(duration: 0.3), value: state)
    .task { await viewer.connect() }
    .onChange(of: scenePhase) { _, phase in
      switch phase {
      case .background: viewer.enterBackground()
      case .active: viewer.returnToForeground()
      default: break
      }
    }
    .onChange(of: state) { _, state in
      UIApplication.shared.isIdleTimerDisabled = !state.isClosed
      if state.isClosed {
        isTyping = false
        Task { await viewer.checkSignIn() }
      }
    }
    .onDisappear { UIApplication.shared.isIdleTimerDisabled = false }
  }

  private func leave() {
    viewer.session.leave()
    onLeave()
  }

  private func retry() {
    hasSeenPicture = false
    Task { await viewer.connect() }
  }
}

extension SessionState {
  var isReconnecting: Bool {
    if case .reconnecting = self { true } else { false }
  }
}
