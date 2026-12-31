import OpenDeskKit
import SwiftUI

struct DevicePage: View {
  let device: SignedInDevice
  let list: DeviceList
  @Environment(\.dismiss) private var dismiss
  @State private var isAsking = false
  @State private var removal = Attempt()

  private var consequence: String {
    list.isThisDevice(device)
      ? "This signs you out here."
      : "It's signed out and loses access to your computers."
  }

  var body: some View {
    FlatList {
      Section {
        LabeledContent(
          "Added", value: device.createdAt.formatted(date: .abbreviated, time: .omitted))
        VStack(alignment: .leading, spacing: 6) {
          Text("Fingerprint")
          Text(device.key.fingerprint)
            .font(.pixel(.figure))
            .foregroundStyle(.secondaryInk)
            .textSelection(.enabled)
        }
      }
      Section {
        Button("Remove", role: .destructive) { isAsking = true }
          .disabled(removal.isRunning)
        ProblemText(removal.problem)
      }
    }
    .navigationTitle(device.label)
    .navigationBarTitleDisplayMode(.inline)
    .alert("Remove \(device.label)?", isPresented: $isAsking) {
      Button("Cancel", role: .cancel) {}
      Button("Remove", role: .destructive, action: remove)
    } message: {
      Text(consequence)
    }
  }

  private func remove() {
    removal.run(explaining: \ServerFailure.explanation) { () async throws(ServerFailure) in
      try await list.remove(device)
      dismiss()
    }
  }
}
