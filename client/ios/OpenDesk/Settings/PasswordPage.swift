import OpenDeskKit
import SwiftUI

struct PasswordPage: View {
  private enum Field { case current, replacement }

  private static let shortest = 10

  let account: Account
  @Environment(\.dismiss) private var dismiss
  @State private var current = ""
  @State private var replacement = ""
  @State private var attempt = Attempt()
  @FocusState private var focus: Field?

  private var isComplete: Bool { !current.isEmpty && replacement.count >= Self.shortest }

  var body: some View {
    FlatList {
      Section {
        SecureField("Current password", text: $current)
          .textContentType(.password)
          .accessibilityLabel("Current password")
          .focused($focus, equals: .current)
          .onAppear { focus = .current }
          .submitLabel(.next)
          .onSubmit { focus = .replacement }
        SecureField(
          "New password", text: $replacement, prompt: Text("New password, at least 10 characters")
        )
        .textContentType(.newPassword)
        .accessibilityLabel("New password, at least 10 characters")
        .focused($focus, equals: .replacement)
        .submitLabel(.done)
        .onSubmit { if isComplete { save() } }
      } footer: {
        Text("This signs you out everywhere else.")
      }
      if attempt.problem != nil {
        Section { ProblemText(attempt.problem) }
      }
    }
    .navigationTitle("Change password")
    .navigationBarTitleDisplayMode(.inline)
    .toolbar {
      ToolbarItem(placement: .confirmationAction) {
        ConfirmButton("Save", isBusy: attempt.isRunning, action: save)
          .disabled(!isComplete)
      }
    }
  }

  private func save() {
    attempt.run(explaining: \ServerFailure.explanation) { () async throws(ServerFailure) in
      try await account.changePassword(from: current, to: replacement)
      dismiss()
    }
  }
}
