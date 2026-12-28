import OpenDeskKit

extension PairingCodeEntry.Problem {
  var explanation: String {
    switch self {
    case .empty: "Enter the code."
    case .containsU: "Codes never contain the letter U. Check that character."
    case .missing(1): "The code is 20 characters. 1 is missing."
    case .missing(let count): "The code is 20 characters. \(count) are missing."
    case .tooLong(let count): "The code is 20 characters. This one has \(count)."
    }
  }
}

extension PairingFailure {
  var explanation: String {
    switch self {
    case .wrongCode:
      "That code is wrong. Compare it with the one on the computer, character by character."
    case .noSuchCode:
      "No computer is waiting with this code. Check it, or get a new one there. If someone you don't know already has access, remove them there first."
    case .expired: "This code has expired. Get a new one on the computer and enter that."
    case .alreadyUsed:
      "Someone else already used this code. Remove their access in the OpenDesk settings on that computer, then pair again."
    case .server(let failure): failure.explanation
    }
  }
}
