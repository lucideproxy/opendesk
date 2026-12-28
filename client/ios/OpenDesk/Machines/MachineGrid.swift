import OpenDeskKit
import SwiftUI

struct MachineGrid: View {
  let machines: [Machine]
  let list: MachineList
  let tiles: Namespace.ID
  let onConnect: (Machine) -> Void
  @Environment(\.verticalSizeClass) private var vertical

  private var artRatio: CGFloat { machines.count == 1 && vertical == .regular ? 1.15 : 2.2 }

  var body: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 16) {
        ProblemText(list.failure?.explanation)
        LazyVGrid(columns: Self.columns, spacing: 16) {
          ForEach(machines) { machine in
            MachineTile(machine: machine, list: list, artRatio: artRatio) { onConnect(machine) }
              .matchedTransitionSource(id: machine.id, in: tiles) {
                $0.clipShape(.rect(cornerRadius: Corner.card))
              }
          }
        }
      }
      .padding(.horizontal, 20)
      .padding(.vertical, 12)
    }
    .refreshable { await list.refresh() }
    .animation(.smooth, value: machines)
  }

  static let columns = [GridItem(.adaptive(minimum: 300, maximum: 520), spacing: 16)]
}

struct LoadingMachines: View {
  @State private var isSlow = false

  var body: some View {
    LazyVGrid(columns: MachineGrid.columns, spacing: 16) {
      if isSlow {
        TileFace(look: DitherLook(scene: .desk, isAwake: false), artRatio: 2.2) {
          Capsule().fill(.field).frame(width: 120, height: 14)
          Capsule().fill(.field).frame(width: 72, height: 14)
        }
        .transition(.opacity)
      }
    }
    .padding(.horizontal, 20)
    .padding(.vertical, 12)
    .frame(maxHeight: .infinity, alignment: .top)
    .animation(.smooth, value: isSlow)
    .accessibilityElement()
    .accessibilityLabel("Loading")
    .task {
      try? await Task.sleep(for: .milliseconds(500))
      isSlow = true
    }
  }
}
