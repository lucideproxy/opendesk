import OpenDeskKit
import SwiftUI

struct ConfirmEmailPage: View {
  let email: String
  let onBack: () -> Void
  @Environment(Account.self) private var account
  @State private var attempt = Attempt()
  @State private var isSent = false

  var body: some View {
    ArtPage(DitherLook(scene: .horizon)) {
      VStack(spacing: 20) {
        PageTitle("Check your email", detail: "Open the link we sent to \(email).")
        ProblemText(attempt.problem)
        PrimaryButton("Back to sign in", action: onBack)
        Button(isSent ? "Sent" : "Send again", action: resend)
          .font(.subheadline)
          .disabled(isSent || attempt.isRunning)
      }
    }
    .toolbarVisibility(.hidden, for: .navigationBar)
  }

  private func resend() {
    attempt.run(explaining: \Account.SignInFailure.explanation) {
      () async throws(Account.SignInFailure) in
      try await account.resendConfirmation(to: email)
      isSent = true
    }
  }
}
