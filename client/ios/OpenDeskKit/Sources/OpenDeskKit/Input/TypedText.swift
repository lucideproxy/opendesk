import Foundation

struct TextChange: Equatable {
  let kept: Int
  let removed: Int
  let added: String

  init(from before: String, to after: String) {
    let old = Array(before)
    let current = Array(after)
    let shared = zip(old, current).prefix { $0 == $1 }.count
    kept = shared
    removed = old.count - shared
    added = String(current[shared...])
  }
}

extension TypedCharacters {
  static func split(_ text: String) -> [TypedCharacters] {
    var parts: [String] = []
    var part = ""
    for scalar in text.unicodeScalars where scalar.properties.generalCategory != .control {
      if part.utf16.count + scalar.utf16.count > longest {
        parts.append(part)
        part = ""
      }
      part.unicodeScalars.append(scalar)
    }
    parts.append(part)
    return parts.compactMap(TypedCharacters.init)
  }
}
