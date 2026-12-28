import OpenDeskKit
import SwiftUI

struct MachinesScreen: View {
  private enum Sheet: Identifiable {
    case pair, settings

    var id: Self { self }
  }

  private enum Page: Equatable { case loading, unreachable, empty, computers }

  let account: Account
  @Environment(\.scenePhase) private var scenePhase
  @State private var list: MachineList
  @State private var watched: Machine?
  @State private var next: Machine?
  @State private var sheet: Sheet?
  @Namespace private var tiles

  init(account: Account) {
    self.account = account
    _list = State(initialValue: MachineList(account: account))
  }

  private var page: Page {
    if let machines = list.machines { return machines.isEmpty ? .empty : .computers }
    return list.failure == nil ? .loading : .unreachable
  }

  private var isRefreshing: Bool { scenePhase == .active && watched == nil }

  var body: some View {
    NavigationStack {
      content
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.page.ignoresSafeArea())
        .animation(.smooth, value: page)
        .navigationTitle("Computers")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar(removing: .title)
        .toolbar { toolbar }
    }
    .environment(\.isArtPaused, watched != nil)
    .sheet(item: $sheet, onDismiss: openNext) { sheet in
      switch sheet {
      case .pair: PairSheet(list: list) { next = $0 }
      case .settings: SettingsSheet(account: account)
      }
    }
    .fullScreenCover(item: $watched) { machine in
      ViewerScreen(machine: machine, account: account)
        .navigationTransition(.zoom(sourceID: machine.id, in: tiles))
    }
    .task(id: isRefreshing) { if isRefreshing { await list.watch() } }
    .task { try? await account.register() }
  }

  @ViewBuilder private var content: some View {
    switch page {
    case .loading: LoadingMachines()
    case .empty: NoMachines(server: account.address, isPairing: sheet == .pair) { sheet = .pair }
    case .computers:
      MachineGrid(machines: list.machines ?? [], list: list, tiles: tiles) { watched = $0 }
    case .unreachable:
      ArtPage(DitherLook(scene: .horizon)) {
        VStack(spacing: 20) {
          PageTitle("No computers to show", detail: list.failure?.explanation)
          PrimaryButton("Try again") { Task { await list.refresh() } }
        }
      }
    }
  }

  @ToolbarContentBuilder private var toolbar: some ToolbarContent {
    if page == .computers {
      ToolbarItem(placement: .topBarLeading) {
        Text("Computers")
          .font(.pixel(.title))
          .foregroundStyle(.ink)
          .fixedSize()
          .accessibilityAddTraits(.isHeader)
      }
      .sharedBackgroundVisibility(.hidden)
    }
    ToolbarItemGroup(placement: .topBarTrailing) {
      if page == .computers {
        Button("Pair a computer", systemImage: "plus") { sheet = .pair }
      }
      Button("Settings", systemImage: "gearshape") { sheet = .settings }
    }
  }

  private func openNext() {
    guard let machine = next else { return }
    next = nil
    watched = machine
  }
}
