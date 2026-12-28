import OpenDeskKit
import SwiftUI

struct MachineTile: View {
  let machine: Machine
  let list: MachineList
  let artRatio: CGFloat
  let onConnect: () -> Void
  @State private var action: MachineAction?

  var body: some View {
    Button(action: onConnect) {
      TileFace(look: machine.look, artRatio: artRatio) {
        Text(machine.name)
          .font(.headline)
          .foregroundStyle(.ink)
          .lineLimit(2)
        Presence(machine: machine)
      }
    }
    .buttonStyle(TileButtonStyle())
    .disabled(!machine.isOnline)
    .accessibilityElement(children: .combine)
    .accessibilityHint(machine.isOnline ? "Connects" : "")
    .overlay(alignment: .bottomTrailing) { menu }
    .contextMenu { MachineActions(machine: machine, action: $action) }
    .modifier(MachineDialogs(machine: machine, list: list, action: $action))
  }

  private var menu: some View {
    Menu {
      MachineActions(machine: machine, action: $action)
    } label: {
      Image(systemName: "ellipsis")
        .font(.body.weight(.semibold))
        .foregroundStyle(.secondaryInk)
        .frame(width: 44, height: 44)
        .contentShape(.rect)
    }
    .accessibilityLabel("Options for \(machine.name)")
    .padding(.trailing, 12)
    .padding(.bottom, 14)
  }
}

struct TileFace<Caption: View>: View {
  let look: DitherLook
  let artRatio: CGFloat
  @ViewBuilder let caption: Caption

  var body: some View {
    VStack(spacing: 0) {
      DitherView(look)
        .aspectRatio(artRatio, contentMode: .fit)
      VStack(alignment: .leading, spacing: 4) { caption }
        .multilineTextAlignment(.leading)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.leading, 20)
        .padding(.trailing, 64)
        .padding(.vertical, 18)
        .background(.card)
    }
    .clipShape(.rect(cornerRadius: Corner.card))
    .overlay { RoundedRectangle(cornerRadius: Corner.card).strokeBorder(.line) }
  }
}

private struct TileButtonStyle: ButtonStyle {
  @Environment(\.accessibilityReduceMotion) private var isMotionReduced

  func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .contentShape(.rect(cornerRadius: Corner.card))
      .scaleEffect(configuration.isPressed && !isMotionReduced ? 0.98 : 1)
      .opacity(configuration.isPressed && isMotionReduced ? 0.8 : 1)
      .animation(.snappy(duration: 0.2), value: configuration.isPressed)
      .hoverEffect(.lift)
  }
}

extension Machine {
  var look: DitherLook { DitherLook(scene: .desk, seed: id.text, isAwake: isOnline) }
}
