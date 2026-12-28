import OpenDeskKit
import SwiftUI

struct ServerPage: View {
  let onChosen: () -> Void
  @Environment(Account.self) private var account
  @State private var address = ""
  @State private var attempt = Attempt()

  var body: some View {
    ArtPage(DitherLook(scene: .desk)) {
      VStack(spacing: 20) {
        HStack(spacing: 12) {
          BrandMark()
            .fill(.accent)
            .frame(width: 34, height: 34)
            .accessibilityHidden(true)
          PageTitle("OpenDesk")
        }
        VStack(alignment: .leading, spacing: 12) {
          TextField("Server address", text: $address, prompt: .hint("Server address"))
            .textFieldStyle(.flat)
            .accessibilityLabel("Server address")
            .textContentType(.URL)
            .keyboardType(.URL)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .submitLabel(.continue)
            .onSubmit(choose)
          ProblemText(attempt.problem)
        }
        PrimaryButton("Continue", isBusy: attempt.isRunning, action: choose)
          .disabled(address.isEmpty)
      }
    }
    .toolbarVisibility(.hidden, for: .navigationBar)
    .onAppear { if address.isEmpty { address = account.address?.typed ?? "" } }
  }

  private func choose() {
    attempt.run(explaining: \Account.ServerChoiceFailure.explanation) {
      () async throws(Account.ServerChoiceFailure) in
      try await account.choose(server: address)
      onChosen()
    }
  }
}

extension ServerAddress {
  var typed: String { origin.hasPrefix("https://") ? name : origin }
}
