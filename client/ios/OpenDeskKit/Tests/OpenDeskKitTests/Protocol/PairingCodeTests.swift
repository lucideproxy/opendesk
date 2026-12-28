import Testing

@testable import OpenDeskKit

struct PairingCodeTests {
  @Test func typingIsGroupedAndForgiving() {
    #expect(PairingCodeEntry("abcdeo1").formatted == "ABCDE-01")
    #expect(PairingCodeEntry(" abcde 0i234-56789 fghjk ").formatted == "ABCDE-01234-56789-FGHJK")
    #expect(PairingCodeEntry("a—b…c").formatted == "ABC")
  }

  @Test(arguments: [
    ("", PairingCodeEntry.Problem.empty),
    ("ABCDU", .containsU),
    ("ABCDE-01234-56789-FGHJ", .missing(1)),
    ("ABCDE", .missing(15)),
    ("ABCDE-01234-56789-FGHJK-9", .tooLong(21)),
  ])
  func mistakesAreNamed(typed: String, problem: PairingCodeEntry.Problem) {
    let entry = PairingCodeEntry(typed)
    #expect(entry.problem == problem)
    #expect(entry.code == nil)
  }

  @Test func aCompleteCodeHasNoProblem() {
    let entry = PairingCodeEntry("abcde-o1234-56789-fghjk")
    #expect(entry.problem == nil)
    #expect(entry.code?.printed == "ABCDE-01234-56789-FGHJK")
  }
}
