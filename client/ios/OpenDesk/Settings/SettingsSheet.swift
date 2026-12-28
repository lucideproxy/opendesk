import OpenDeskKit
import SwiftUI

struct SettingsSheet: View {
  let account: Account
  @Environment(\.dismiss) private var dismiss
  @State private var list: DeviceList
  @State private var leaving = Attempt()

  init(account: Account) {
    self.account = account
    _list = State(initialValue: DeviceList(account: account))
  }

  var body: some View {
    NavigationStack {
      FlatList {
        VStack(spacing: 20) {
          SheetArt(DitherLook(scene: .horizon))
          PageTitle("Settings")
            .padding(.horizontal, 4)
        }
      } content: {
        Section {
          LabeledContent("Email", value: account.login?.email ?? "")
          NavigationLink("Change password") { PasswordPage(account: account) }
        }
        Section("Signed-in devices") { devices }
        if let address = account.address {
          Section("Server") {
            LabeledContent(account.configuration?.name ?? "Address", value: address.name)
          }
        }
        Section {
          Button("Sign out", role: .destructive, action: signOut)
            .disabled(leaving.isRunning)
          ProblemText(leaving.problem)
        }
      }
      .contentMargins(.top, 0, for: .scrollContent)
      .navigationTitle("Settings")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar(removing: .title)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("Close", systemImage: "xmark") { dismiss() }
        }
      }
    }
    .task { await list.refresh() }
  }

  @ViewBuilder private var devices: some View {
    if let devices = list.devices {
      ForEach(devices) { device in
        NavigationLink {
          DevicePage(device: device, list: list)
        } label: {
          LabeledContent {
            if list.isThisDevice(device) { Text("This \(DeviceName.kind)") }
          } label: {
            Text(device.label)
          }
        }
      }
    } else if let failure = list.failure {
      ProblemText(failure.explanation)
      Button("Try again") { Task { await list.refresh() } }
    } else {
      ProgressView()
        .frame(maxWidth: .infinity)
    }
  }

  private func signOut() {
    leaving.run(explaining: \ServerFailure.explanation) { () async throws(ServerFailure) in
      try await account.signOut()
    }
  }
}
