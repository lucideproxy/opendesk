import Foundation
import Testing

@testable import OpenDeskKit

struct PairingCodeEditTests {
  private func edit(_ text: String, at location: Int, removing length: Int = 0, _ typed: String)
    -> PairingCodeEdit
  {
    PairingCodeEdit(
      of: text, replacing: NSRange(location: location, length: length), with: typed)
  }

  @Test func typingKeepsTheCaretBehindTheLastCharacter() {
    var (text, caret) = ("", 0)
    for character in "abcde12345fghjk67890" {
      let next = edit(text, at: caret, String(character))
      (text, caret) = (next.text, next.caret)
    }
    #expect(text == "ABCDE-12345-FGHJK-67890")
    #expect(caret == text.count)
  }

  @Test func aPastedCodeIsTidiedUp() {
    let pasted = edit("", at: 0, " abcde 12345 fghjk 6789o\n")
    #expect(pasted.text == "ABCDE-12345-FGHJK-67890")
    #expect(pasted.caret == 23)
  }

  @Test func aCharacterInTheMiddleCanBeCorrected() {
    let removed = edit("ABCDE-12345-FG", at: 7, removing: 1, "")
    #expect(removed.text == "ABCDE-1345F-G")
    #expect(removed.caret == 7)
    let corrected = edit(removed.text, at: removed.caret, "9")
    #expect(corrected.text == "ABCDE-19345-FG")
    #expect(corrected.caret == 8)
  }

  @Test func deletingADashDeletesTheCharacterBeforeIt() {
    let shorter = edit("ABCDE-1", at: 5, removing: 1, "")
    #expect(shorter.text == "ABCD1")
    #expect(shorter.caret == 4)
  }

  @Test func aRangeOutsideTheTextIsHarmless() {
    #expect(edit("AB", at: 9, removing: 4, "c").text == "ABC")
  }
}
