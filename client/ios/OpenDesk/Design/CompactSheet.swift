import SwiftUI

struct CompactSheet<Content: View, Confirmation: View>: View {
  private let content: Content
  private let confirmation: Confirmation
  @Environment(\.dismiss) private var dismiss
  @State private var contentHeight: CGFloat = 360
  @State private var barHeight: CGFloat = 60

  init(@ViewBuilder content: () -> Content, @ViewBuilder confirmation: () -> Confirmation) {
    self.content = content()
    self.confirmation = confirmation()
  }

  init(@ViewBuilder content: () -> Content) where Confirmation == EmptyView {
    self.init(content: content, confirmation: { EmptyView() })
  }

  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(spacing: 20) { content }
          .padding(.horizontal, 20)
          .padding(.bottom, 28)
          .onGeometryChange(for: CGFloat.self) {
            $0.size.height
          } action: {
            contentHeight = $0
          }
      }
      .scrollBounceBehavior(.basedOnSize)
      .onGeometryChange(for: CGFloat.self) {
        $0.safeAreaInsets.top
      } action: {
        barHeight = $0
      }
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("Close", systemImage: "xmark") { dismiss() }
        }
        if Confirmation.self != EmptyView.self {
          ToolbarItem(placement: .confirmationAction) { confirmation }
        }
      }
    }
    .presentationDetents([.height(contentHeight + barHeight)])
    .presentationBackground(Color.card)
  }
}
