import OpenDeskKit
import SwiftUI

struct ArtPage<Content: View>: View {
  let look: DitherLook
  private let page: Content
  @Environment(\.horizontalSizeClass) private var horizontal
  @Environment(\.verticalSizeClass) private var vertical

  init(_ look: DitherLook, @ViewBuilder content: () -> Content) {
    self.look = look
    page = content()
  }

  private var content: some View {
    page.fixedSize(horizontal: false, vertical: true)
  }

  var body: some View {
    Group {
      if horizontal == .regular, vertical == .regular {
        card
      } else if vertical == .compact {
        sideBySide
      } else {
        stacked
      }
    }
    .background(Color.page.ignoresSafeArea())
  }

  private var stacked: some View {
    GeometryReader { room in
      ScrollView {
        VStack(spacing: 0) {
          DitherView(look.fading(.bottom))
            .frame(minHeight: 150, maxHeight: .infinity)
            .padding(.top, -room.safeAreaInsets.top)
          content
            .padding(24)
        }
        .frame(minHeight: room.size.height)
      }
      .scrollBounceBehavior(.basedOnSize)
      .scrollDismissesKeyboard(.interactively)
    }
  }

  private var sideBySide: some View {
    HStack(spacing: 0) {
      DitherView(look.fading(.trailing))
        .ignoresSafeArea()
      GeometryReader { room in
        ScrollView {
          content
            .padding(24)
            .frame(minHeight: room.size.height)
        }
        .scrollBounceBehavior(.basedOnSize)
        .scrollDismissesKeyboard(.interactively)
      }
      .ignoresSafeArea(.container, edges: .top)
    }
  }

  private var card: some View {
    GeometryReader { room in
      ScrollView {
        VStack(spacing: 0) {
          DitherView(look)
            .frame(height: 220)
          content
            .padding(28)
        }
        .background(.card)
        .clipShape(.rect(cornerRadius: Corner.card))
        .overlay { RoundedRectangle(cornerRadius: Corner.card).strokeBorder(.line) }
        .frame(width: min(440, room.size.width - 48))
        .padding(.vertical, 24)
        .frame(maxWidth: .infinity, minHeight: room.size.height)
      }
      .scrollBounceBehavior(.basedOnSize)
    }
  }
}

struct PageTitle: View {
  let text: Text
  var detail: String?

  init(_ text: LocalizedStringKey, detail: String? = nil) {
    self.text = Text(text)
    self.detail = detail
  }

  init(verbatim text: String, detail: String? = nil) {
    self.text = Text(verbatim: text)
    self.detail = detail
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 8) {
      text
        .font(.pixel(.heading))
        .foregroundStyle(.ink)
        .accessibilityAddTraits(.isHeader)
      if let detail {
        Text(detail)
          .font(.subheadline)
          .foregroundStyle(.secondaryInk)
      }
    }
    .fixedSize(horizontal: false, vertical: true)
    .frame(maxWidth: .infinity, alignment: .leading)
  }
}
