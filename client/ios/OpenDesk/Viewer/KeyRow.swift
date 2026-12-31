import OpenDeskKit
import SwiftUI

struct KeyRow: View {
  static let height: CGFloat = 48
  static let room: CGFloat = height + 16

  private enum Face {
    case symbol(String)
    case word(String)
  }

  let viewer: Viewer
  @Binding var isTyping: Bool
  let glass: Namespace.ID

  private var keyboard: ScreenKeyboard { viewer.session.control.screenKeyboard }

  private var modifiers: [(ModifierKey, String, Face)] {
    if viewer.machine.platform == .macos {
      return [
        (.control, "Control", .symbol("control")), (.option, "Option", .symbol("option")),
        (.shift, "Shift", .symbol("shift")), (.command, "Command", .symbol("command")),
      ]
    }
    return [
      (.control, "Control", .word("ctrl")), (.option, "Alt", .word("alt")),
      (.shift, "Shift", .symbol("shift")), (.command, "Windows key", .word("win")),
    ]
  }

  var body: some View {
    HStack(spacing: 10) {
      HStack(spacing: 0) {
        key("Escape", .word("esc")) { keyboard.press(.escape) }
        key("Tab", .symbol("arrow.right.to.line")) { keyboard.press(.tab) }
        ForEach(modifiers, id: \.0) { modifier, label, face in
          key(label, face, isOn: keyboard.modifiers.contains(modifier)) {
            keyboard.toggle(modifier)
          }
        }
        arrow("Left", "arrow.left", .arrowLeft)
        arrow("Up", "arrow.up", .arrowUp)
        arrow("Down", "arrow.down", .arrowDown)
        arrow("Right", "arrow.right", .arrowRight)
      }
      .padding(.horizontal, 6)
      .frame(maxWidth: 560)
      .glassEffect(.regular.interactive(), in: .capsule)
      .glassEffectID("controls", in: glass)
      Button {
        isTyping = false
      } label: {
        Image(systemName: "keyboard.chevron.compact.down").controlFace()
      }
      .accessibilityLabel("Hide keyboard")
      .glassEffect(.regular.interactive(), in: .circle)
      .glassEffectID("leave", in: glass)
    }
    .buttonStyle(.plain)
    .dynamicTypeSize(...DynamicTypeSize.xLarge)
    .padding(.horizontal, 8)
    .padding(.vertical, 8)
  }

  private func key(
    _ label: String, _ face: Face, isOn: Bool = false, action: @escaping () -> Void
  ) -> some View {
    Button(action: action) { cap(face, isOn: isOn) }
      .accessibilityLabel(label)
      .accessibilityAddTraits(isOn ? .isSelected : [])
  }

  private func arrow(_ label: String, _ symbol: String, _ code: KeyCode) -> some View {
    cap(.symbol(symbol))
      .modifier(HoldableKey(keyboard: keyboard, code: code))
      .accessibilityLabel(label)
  }

  private func cap(_ face: Face, isOn: Bool = false) -> some View {
    Group {
      switch face {
      case .symbol(let name): Image(systemName: name)
      case .word(let word): Text(word).lineLimit(1).minimumScaleFactor(0.6)
      }
    }
    .font(.footnote.weight(.semibold))
    .foregroundStyle(isOn ? .white : .primary)
    .frame(maxWidth: .infinity, minHeight: Self.height)
    .background { if isOn { Circle().fill(.violet).frame(width: 34, height: 34) } }
    .contentShape(.rect)
  }
}

private struct HoldableKey: ViewModifier {
  let keyboard: ScreenKeyboard
  let code: KeyCode
  @GestureState private var isDown = false

  func body(content: Content) -> some View {
    content
      .opacity(isDown ? 0.4 : 1)
      .gesture(DragGesture(minimumDistance: 0).updating($isDown) { _, isDown, _ in isDown = true })
      .onChange(of: isDown) { isDown ? keyboard.hold(code) : keyboard.letGo() }
      .onDisappear { keyboard.letGo() }
      .accessibilityElement()
      .accessibilityAddTraits(.isButton)
      .accessibilityAction { keyboard.press(code) }
  }
}
