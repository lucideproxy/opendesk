import OpenDeskKit
import SwiftUI

struct ResetPasswordPage: View {
  @Environment(Account.self) private var account
  @Environment(\.dismiss) private var dismiss
  @State private var email = ""
  @State private var sentTo: String?
  @State private var attempt = Attempt()

  var body: some View {
    ArtPage(DitherLook(scene: .horizon)) {
      VStack(spacing: 20) {
        if let sentTo {
          PageTitle(
            "Check your email", detail: "If \(sentTo) has an account, a link is on its way.")
          PrimaryButton("Back to sign in") { dismiss() }
        } else {
          PageTitle("Reset your password")
          VStack(alignment: .leading, spacing: 12) {
            TextField("Email", text: $email, prompt: .hint("Email"))
              .textFieldStyle(.flat)
              .accessibilityLabel("Email")
              .textContentType(.username)
              .keyboardType(.emailAddress)
              .textInputAutocapitalization(.never)
              .autocorrectionDisabled()
              .submitLabel(.send)
              .onSubmit(send)
            ProblemText(attempt.problem)
          }
          PrimaryButton("Send link", isBusy: attempt.isRunning, action: send)
            .disabled(!email.contains("@"))
        }
      }
    }
    .navigationBarTitleDisplayMode(.inline)
    .toolbarBackgroundVisibility(.hidden, for: .navigationBar)
  }

  private func send() {
    email = email.trimmingCharacters(in: .whitespacesAndNewlines)
    attempt.run(explaining: \Account.SignInFailure.explanation) {
      () async throws(Account.SignInFailure) in
      try await account.requestPasswordReset(for: email)
      sentTo = email
    }
  }
}
