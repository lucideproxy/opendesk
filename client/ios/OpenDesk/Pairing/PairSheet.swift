import OpenDeskKit
import SwiftUI

struct PairSheet: View {
  fileprivate enum Step: Equatable {
    case code
    case confirm(PairingPreview)
    case paired(PairingPreview)
  }

  let list: MachineList
  let onConnect: (Machine) -> Void
  @Environment(Account.self) private var account
  @Environment(\.dismiss) private var dismiss
  @State private var step = Step.code
  @State private var typed = ""
  @State private var attempt = Attempt()

  private var machine: Machine? {
    guard case .paired(let preview) = step else { return nil }
    return list.machines?.first { $0.id == preview.host.machineId }
  }

  var body: some View {
    CompactSheet {
      SheetArt(step.look)
      page
    } confirmation: {
      confirmation
    }
    .animation(.smooth, value: step)
    .task(id: step) {
      guard case .paired = step else { return }
      while machine?.isOnline != true, !Task.isCancelled {
        await list.refresh()
        try? await Task.sleep(for: .milliseconds(500))
      }
    }
  }

  @ViewBuilder private var page: some View {
    switch step {
    case .code:
      PageTitle("Pair a computer", detail: "Enter the code OpenDesk shows on that computer.")
      VStack(alignment: .leading, spacing: 12) {
        CodeField(text: $typed, onSubmit: lookUp)
          .onChange(of: typed) { attempt.problem = nil }
          .padding(.horizontal, 16)
          .frame(minHeight: 56)
          .background(.field, in: .rect(cornerRadius: Corner.field))
        ProblemText(attempt.problem)
      }
    case .confirm(let preview):
      PageTitle("Pair \(preview.host.name)?", detail: "Continue only if this is your computer.")
      ProblemText(attempt.problem)
    case .paired(let preview):
      PageTitle("\(preview.host.name) is paired")
      if let key = account.deviceKey {
        FingerprintField(fingerprint: key.fingerprint)
      }
    }
  }

  @ViewBuilder private var confirmation: some View {
    switch step {
    case .code:
      ConfirmButton("Continue", isBusy: attempt.isRunning, action: lookUp)
        .disabled(typed.isEmpty)
    case .confirm(let preview):
      ConfirmButton("Pair", isBusy: attempt.isRunning) { pair(preview) }
    case .paired:
      ConfirmButton("Connect", isBusy: machine?.isOnline != true, action: connect)
    }
  }

  private func lookUp() {
    let entry = PairingCodeEntry(typed)
    guard let code = entry.code else {
      attempt.problem = entry.problem?.explanation
      return
    }
    attempt.run(explaining: \PairingFailure.explanation) { () async throws(PairingFailure) in
      step = .confirm(try await account.lookUp(code))
    }
  }

  private func pair(_ preview: PairingPreview) {
    attempt.run(explaining: \PairingFailure.explanation) { () async throws(PairingFailure) in
      try await account.pair(preview)
      step = .paired(preview)
    }
  }

  private func connect() {
    guard let machine else { return }
    onConnect(machine)
    dismiss()
  }
}

extension PairSheet.Step {
  fileprivate var look: DitherLook {
    switch self {
    case .code: DitherLook(scene: .pointer)
    case .confirm(let preview), .paired(let preview):
      DitherLook(scene: .doorway, seed: preview.host.machineId.text)
    }
  }
}
