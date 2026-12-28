import OpenDeskKit
import SwiftUI

@main
struct OpenDeskApp: App {
  @State private var account = Account(
    secrets: Keychain(service: AppFacts.identifier), transport: PrivateHTTP(),
    preferences: .standard, deviceLabel: "OpenDesk on \(DeviceName.kind)",
    defaultServer: AppFacts.presetServer)

  var body: some Scene {
    WindowGroup {
      RootScreen()
        .environment(account)
    }
  }
}
