import SwiftUI

struct PrimaryButton: View {
  let title: Text
  var isBusy = false
  let action: () -> Void

  init(_ title: LocalizedStringKey, isBusy: Bool = false, action: @escaping () -> Void) {
    self.title = Text(title)
    self.isBusy = isBusy
    self.action = action
  }

  init(verbatim title: String, action: @escaping () -> Void) {
    self.title = Text(verbatim: title)
    self.action = action
  }

  var body: some View {
    Button(action: action) {
      title
        .opacity(isBusy ? 0 : 1)
        .overlay { if isBusy { ProgressView().tint(.white) } }
    }
    .buttonStyle(FlatButtonStyle())
    .allowsHitTesting(!isBusy)
    .accessibilityValue(isBusy ? "In progress" : "")
  }
}

private struct FlatButtonStyle: ButtonStyle {
  @Environment(\.isEnabled) private var isEnabled

  func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .font(.body.weight(.semibold))
      .multilineTextAlignment(.center)
      .foregroundStyle(isEnabled ? AnyShapeStyle(.white) : AnyShapeStyle(.accent.opacity(0.75)))
      .padding(.horizontal, 16)
      .padding(.vertical, 8)
      .frame(maxWidth: .infinity, minHeight: 52)
      .background(.violet.opacity(isEnabled ? 1 : 0.2))
      .clipShape(.rect(cornerRadius: Corner.field))
      .opacity(configuration.isPressed ? 0.75 : 1)
      .contentShape(.rect)
      .hoverEffect(.highlight)
  }
}
