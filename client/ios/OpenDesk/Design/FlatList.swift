import SwiftUI

struct FlatList<Header: View, Content: View>: View {
  private let header: Header
  private let content: Content

  init(@ViewBuilder header: () -> Header, @ViewBuilder content: () -> Content) {
    self.header = header()
    self.content = content()
  }

  init(@ViewBuilder content: () -> Content) where Header == EmptyView {
    self.init(header: { EmptyView() }, content: content)
  }

  var body: some View {
    List {
      if Header.self != EmptyView.self {
        Section { header }
          .listRowInsets(EdgeInsets())
          .listRowSeparator(.hidden)
          .listRowBackground(Color.clear)
      }
      Group { content }
        .listRowBackground(Color.card)
        .listRowSeparatorTint(.line)
    }
    .listStyle(.insetGrouped)
    .scrollContentBackground(.hidden)
    .background(Color.page.ignoresSafeArea())
  }
}
