import OpenDeskKit
import SwiftUI

private struct SignInInstructions: View {
  let account: Account
  let title: LocalizedStringKey

  private var signIn: String {
    let who = account.login?.email ?? "this account"
    return
      "Open the host app on that computer. Choose Sign In and use \(who). If it asks for a server, use this address."
  }

  var body: some View {
    PageTitle(title, detail: signIn)
    if let server = account.address { CopyField(value: server.origin) }
  }
}

struct NoMachines: View {
  let account: Account
  let refresh: () -> Void

  var body: some View {
    ArtPage(DitherLook(scene: .desk)) {
      VStack(spacing: 20) {
        SignInInstructions(account: account, title: "No computers yet")
        PrimaryButton("Refresh computers", action: refresh)
      }
    }
  }
}

struct AddComputerSheet: View {
  let account: Account
  let list: MachineList
  @Environment(\.dismiss) private var dismiss

  var body: some View {
    CompactSheet {
      SheetArt(DitherLook(scene: .pointer))
      SignInInstructions(account: account, title: "Add a computer")
    } confirmation: {
      ConfirmButton("Done") {
        dismiss()
        Task { await list.refresh() }
      }
    }
  }
}
