import OpenDeskKit
import SwiftUI

struct CredentialsPage: View {
  private enum Field { case name, email, password }

  private static let shortestPassword = 10

  let isCreating: Bool
  @Binding var path: [SignInStep]
  @Environment(Account.self) private var account
  @State private var name = ""
  @State private var email = ""
  @State private var password = ""
  @State private var attempt = Attempt()
  @FocusState private var focus: Field?

  private var isComplete: Bool {
    let hasName = !isCreating || !name.trimmingCharacters(in: .whitespaces).isEmpty
    let length = isCreating ? Self.shortestPassword : 1
    return hasName && email.contains("@") && password.count >= length
  }

  private var title: LocalizedStringKey {
    if isCreating { return "Create an account" }
    return account.configuration.map { "Sign in to \($0.name)" } ?? "Sign in"
  }

  var body: some View {
    ArtPage(DitherLook(scene: .desk)) {
      VStack(spacing: 20) {
        PageTitle(title, detail: account.hasSessionEnded ? "Your session ended." : nil)
        fields
        PrimaryButton(
          isCreating ? "Create account" : "Sign in", isBusy: attempt.isRunning, action: submit
        )
        .disabled(!isComplete)
        links
      }
    }
    .navigationBarTitleDisplayMode(.inline)
    .toolbarBackgroundVisibility(.hidden, for: .navigationBar)
    .task { if account.configuration == nil { findServer() } }
  }

  private var fields: some View {
    VStack(alignment: .leading, spacing: 12) {
      if isCreating {
        TextField("Name", text: $name, prompt: .hint("Name"))
          .textContentType(.name)
          .accessibilityLabel("Name")
          .focused($focus, equals: .name)
          .submitLabel(.next)
          .onSubmit { focus = .email }
      }
      TextField("Email", text: $email, prompt: .hint("Email"))
        .textContentType(isCreating ? .emailAddress : .username)
        .accessibilityLabel("Email")
        .keyboardType(.emailAddress)
        .textInputAutocapitalization(.never)
        .autocorrectionDisabled()
        .focused($focus, equals: .email)
        .submitLabel(.next)
        .onSubmit { focus = .password }
      SecureField(
        "Password", text: $password,
        prompt: .hint(isCreating ? "Password, at least 10 characters" : "Password")
      )
      .textContentType(isCreating ? .newPassword : .password)
      .accessibilityLabel(isCreating ? "Password, at least 10 characters" : "Password")
      .focused($focus, equals: .password)
      .submitLabel(.go)
      .onSubmit { if isComplete { submit() } }
      ProblemText(attempt.problem)
    }
    .textFieldStyle(.flat)
  }

  @ViewBuilder private var links: some View {
    ViewThatFits {
      HStack { linkButtons }
      VStack(spacing: 12) { linkButtons }
    }
    .font(.subheadline)
    .frame(minHeight: 32)
  }

  @ViewBuilder private var linkButtons: some View {
    if isCreating {
      Button("Sign in instead") { leave(to: [.signIn]) }
    } else {
      if account.configuration?.isSignupOpen == true {
        Button("Create an account") { leave(to: path + [.createAccount]) }
      }
      if account.configuration?.sendsEmail == true {
        Spacer(minLength: 0)
        Button("Forgot password?") { leave(to: path + [.resetPassword]) }
      }
    }
  }

  private func leave(to steps: [SignInStep]) {
    password = ""
    attempt.problem = nil
    path = steps
  }

  private func findServer() {
    guard let address = account.address else { return }
    attempt.run(explaining: \Account.ServerChoiceFailure.explanation) {
      () async throws(Account.ServerChoiceFailure) in
      try await account.choose(server: address.origin)
    }
  }

  private func submit() {
    guard account.configuration != nil else { return findServer() }
    focus = nil
    email = email.trimmingCharacters(in: .whitespacesAndNewlines)
    let steps = path
    attempt.run(explaining: \Account.SignInFailure.explanation) {
      () async throws(Account.SignInFailure) in
      let outcome =
        isCreating
        ? try await account.createAccount(name: name, email: email, password: password)
        : try await account.signIn(email: email, password: password)
      if outcome == .needsConfirmation, path == steps { path.append(.confirmEmail(email)) }
    }
  }
}
