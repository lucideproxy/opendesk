import OpenDeskKit
import SwiftUI

struct ViewerControls: View {
  private enum Form: Equatable { case waiting, handle, cluster, keys }

  private static let secondsShown = 4.0
  private static let handleGap: CGFloat = 10

  let viewer: Viewer
  @Binding var isTyping: Bool
  let isLive: Bool
  let onLeave: () -> Void
  @Environment(\.accessibilityReduceMotion) private var isMotionReduced
  @Environment(\.accessibilityVoiceOverEnabled) private var isVoiceOverOn
  @Environment(\.accessibilitySwitchControlEnabled) private var isSwitchControlOn
  @State private var isExpanded = true
  @State private var isMenuOpen = false
  @State private var touches = 0
  @State private var bottomInset: CGFloat = 0
  @Namespace private var glass

  private var form: Form {
    if !isLive { return .waiting }
    if isTyping { return .keys }
    return isExpanded ? .cluster : .handle
  }

  private var hidesWhenIdle: Bool {
    form == .cluster && !isMenuOpen && !isVoiceOverOn && !isSwitchControlOn
  }

  var body: some View {
    GlassEffectContainer(spacing: 10) {
      switch form {
      case .waiting: waiting.padding(.bottom, 8)
      case .handle: handle
      case .cluster: cluster.padding(.bottom, 8)
      case .keys: KeyRow(viewer: viewer, isTyping: $isTyping, glass: glass)
      }
    }
    .dynamicTypeSize(...DynamicTypeSize.accessibility1)
    .animation(isMotionReduced ? .easeOut(duration: 0.15) : .bouncy(duration: 0.4), value: form)
    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
    .onGeometryChange(for: CGFloat.self, of: \.safeAreaInsets.bottom) { bottomInset = $0 }
    .task(id: IdleTimer(touches: touches, isRunning: hidesWhenIdle)) {
      guard hidesWhenIdle else { return }
      try? await Task.sleep(for: .seconds(Self.secondsShown))
      if !Task.isCancelled { isExpanded = false }
    }
  }

  private var waiting: some View {
    HStack(spacing: 10) {
      if viewer.session.state.isReconnecting {
        HStack(spacing: 10) {
          ProgressView()
          Text("Reconnecting").font(.subheadline.weight(.medium))
        }
        .padding(.horizontal, 18)
        .frame(height: 48)
        .glassEffect(.regular, in: .capsule)
        .glassEffectID("controls", in: glass)
        .accessibilityElement(children: .combine)
        .onAppear { AccessibilityNotification.Announcement("Reconnecting").post() }
      }
      leaveButton
    }
  }

  private var leaveButton: some View {
    Button(action: onLeave) {
      Image(systemName: "xmark")
        .controlFace()
    }
    .buttonStyle(.plain)
    .accessibilityLabel("Disconnect")
    .glassEffect(.regular.interactive(), in: .circle)
    .glassEffectID("leave", in: glass)
  }

  private var handle: some View {
    Button {
      isExpanded = true
    } label: {
      Capsule()
        .fill(.primary.opacity(0.7))
        .frame(width: 34, height: 4)
        .frame(width: 64, height: 20)
        .glassEffect(.regular.interactive(), in: .capsule)
        .glassEffectID("controls", in: glass)
        .padding(.horizontal, 12)
        .padding(.top, 16)
        .padding(.bottom, Self.handleGap)
        .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .accessibilityLabel("Show controls")
    .offset(y: bottomInset)
  }

  private var cluster: some View {
    HStack(spacing: 10) {
      HStack(spacing: 0) {
        if !viewer.session.isViewOnly {
          Button {
            isTyping = true
          } label: {
            Image(systemName: "keyboard").controlFace()
          }
          .accessibilityLabel("Keyboard")
          Button {
            viewer.pointerMode = viewer.pointerMode == .touch ? .trackpad : .touch
            touches += 1
          } label: {
            Label(viewer.pointerMode.name, systemImage: viewer.pointerMode.symbol)
              .contentTransition(.symbolEffect(.replace))
              .font(.subheadline.weight(.medium))
              .padding(.horizontal, 10)
              .frame(height: 48)
              .contentShape(.rect)
          }
          .accessibilityLabel("Pointer")
          .accessibilityValue(viewer.pointerMode.name)
        }
        ViewerMenu(viewer: viewer, isOpen: $isMenuOpen)
      }
      .padding(.horizontal, 6)
      .glassEffect(.regular.interactive(), in: .capsule)
      .glassEffectID("controls", in: glass)
      leaveButton
    }
    .buttonStyle(.plain)
  }
}

private struct IdleTimer: Equatable {
  let touches: Int
  let isRunning: Bool
}

extension View {
  func controlFace() -> some View {
    font(.body.weight(.medium))
      .frame(width: 48, height: 48)
      .contentShape(.rect)
  }
}

extension PointerMode {
  fileprivate var name: String { self == .touch ? "Touch" : "Trackpad" }
  fileprivate var symbol: String { self == .touch ? "hand.tap" : "cursorarrow" }
}
