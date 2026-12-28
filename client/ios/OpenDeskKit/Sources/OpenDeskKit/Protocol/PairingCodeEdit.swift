import Foundation

public struct PairingCodeEdit: Equatable, Sendable {
  public let text: String
  public let caret: Int

  public init(of text: String, replacing range: NSRange, with typed: String) {
    let characters = Array(text)
    var start = min(max(range.location, 0), characters.count)
    let end = min(max(range.location + range.length, start), characters.count)
    let deletesOnlyADash = typed.isEmpty && characters[start..<end] == ["-"]
    if deletesOnlyADash { start = max(start - 1, 0) }
    let before = PairingCodeEntry(String(characters[..<start]) + typed).characters
    let after = PairingCodeEntry(String(characters[end...])).characters
    self.text = PairingCodeEntry(before + after).formatted
    caret = before.count + max(before.count - 1, 0) / PairingCode.groupLength
  }
}
