import SwiftUI

struct CopyField: View {
  let label: LocalizedStringKey?
  let value: String
  @State private var copies = 0
  @State private var isCopied = false

  private var wrappedWithoutHyphens: String {
    value.map(String.init).joined(separator: "\u{200B}")
  }

  init(_ label: LocalizedStringKey? = nil, value: String) {
    self.label = label
    self.value = value
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 8) {
      if let label {
        Text(label)
          .font(.subheadline)
          .foregroundStyle(.secondaryInk)
      }
      Button(action: copy) {
        HStack(spacing: 12) {
          Text(verbatim: wrappedWithoutHyphens)
            .font(.subheadline.monospaced())
            .foregroundStyle(.ink)
            .multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, alignment: .leading)
          Image(systemName: isCopied ? "checkmark" : "square.on.square")
            .foregroundStyle(.accent)
            .contentTransition(.symbolEffect(.replace))
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(minHeight: 52)
        .background(.field, in: .rect(cornerRadius: Corner.field))
        .contentShape(.rect)
      }
      .buttonStyle(.plain)
      .accessibilityLabel(value)
      .accessibilityHint("Copies")
      .sensoryFeedback(.success, trigger: copies)
    }
    .task(id: copies) {
      guard copies > 0 else { return }
      isCopied = true
      try? await Task.sleep(for: .seconds(2))
      if !Task.isCancelled { isCopied = false }
    }
  }

  private func copy() {
    UIPasteboard.general.string = value
    copies += 1
  }
}
