import OpenDeskKit
import SwiftUI

struct RootScreen: View {
  @Environment(Account.self) private var account
  @Environment(\.scenePhase) private var scenePhase

  var body: some View {
    ZStack {
      Color.page.ignoresSafeArea()
      switch account.phase {
      case .locked: EmptyView()
      case .signedOut: SignInScreen(account: account)
      case .signedIn: MachinesScreen(account: account)
      }
    }
    .animation(.smooth, value: account.phase)
    .onAppear(perform: unlock)
    .onReceive(
      NotificationCenter.default.publisher(
        for: UIApplication.protectedDataDidBecomeAvailableNotification)
    ) { _ in unlock() }
    .task(id: scenePhase) {
      guard scenePhase == .active else { return }
      unlock()
      await account.confirmSession()
      await account.loadConfiguration()
    }
  }

  private func unlock() {
    if UIApplication.shared.isProtectedDataAvailable { account.restore() }
  }
}
