import SwiftUI

extension Font {
  static func pixel(_ style: PixelStyle) -> Font {
    .custom(PixelStyle.fontName, size: style.size, relativeTo: style.reference)
  }
}

extension UIFont {
  static func pixel(_ style: PixelStyle) -> UIFont {
    let font = UIFont(name: PixelStyle.fontName, size: style.size)
    return UIFontMetrics(forTextStyle: style.textStyle)
      .scaledFont(for: font ?? .monospacedSystemFont(ofSize: style.size, weight: .regular))
  }
}

enum PixelStyle {
  static let fontName = "GeistPixel-Square"

  case title, heading, code, figure

  var size: CGFloat {
    switch self {
    case .title: 32
    case .heading: 26
    case .code: 22
    case .figure: 13
    }
  }

  fileprivate var textStyle: UIFont.TextStyle {
    switch self {
    case .title: .largeTitle
    case .heading: .title1
    case .code: .title2
    case .figure: .footnote
    }
  }

  var reference: Font.TextStyle {
    switch self {
    case .title: .largeTitle
    case .heading: .title
    case .code: .title2
    case .figure: .footnote
    }
  }
}
