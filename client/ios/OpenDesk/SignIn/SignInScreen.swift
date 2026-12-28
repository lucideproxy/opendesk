import OpenDeskKit
import SwiftUI

enum SignInStep: Hashable {
  case signIn, createAccount, resetPassword
  case confirmEmail(String)
}

struct SignInScreen: View {
  @State private var path: [SignInStep]

  init(account: Account) {
    _path = State(initialValue: account.address == nil ? [] : [.signIn])
  }

  var body: some View {
    NavigationStack(path: $path) {
      ServerPage { path = [.signIn] }
        .navigationDestination(for: SignInStep.self) { step in
          switch step {
          case .signIn: CredentialsPage(isCreating: false, path: $path)
          case .createAccount: CredentialsPage(isCreating: true, path: $path)
          case .resetPassword: ResetPasswordPage()
          case .confirmEmail(let email): ConfirmEmailPage(email: email) { path = [.signIn] }
          }
        }
    }
  }
}
