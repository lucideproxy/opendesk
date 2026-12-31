import OpenDeskKit
import SwiftUI

enum MachineAction: Identifiable {
  case rename, details, disconnect, remove

  var id: Self { self }
}

struct MachineActions: View {
  let machine: Machine
  @Binding var action: MachineAction?

  var body: some View {
    Button("Rename", systemImage: "pencil") { action = .rename }
    Button("Details", systemImage: "info") { action = .details }
    if machine.isOnline {
      Button("Disconnect everyone", systemImage: "person.slash") { action = .disconnect }
    }
    Button("Remove", systemImage: "trash", role: .destructive) { action = .remove }
  }
}

struct MachineDialogs: ViewModifier {
  let machine: Machine
  let list: MachineList
  @Binding var action: MachineAction?
  @State private var name = ""
  @State private var attempt = Attempt()

  func body(content: Content) -> some View {
    content
      .alert("Rename computer", isPresented: shows(.rename)) {
        TextField("Name", text: $name)
        Button("Cancel", role: .cancel) {}
        Button("Save", action: rename)
          .disabled(MachineName(name) == nil)
      }
      .alert("Disconnect everyone from \(machine.name)?", isPresented: shows(.disconnect)) {
        Button("Cancel", role: .cancel) {}
        Button("Disconnect", role: .destructive) {
          run { () async throws(ServerFailure) in try await list.disconnectEveryone(from: machine) }
        }
      } message: {
        Text("Running sessions end now. Nobody loses access.")
      }
      .alert("Remove \(machine.name)?", isPresented: shows(.remove)) {
        Button("Cancel", role: .cancel) {}
        Button("Remove", role: .destructive) {
          run { () async throws(ServerFailure) in try await list.remove(machine) }
        }
      } message: {
        Text("Sign in again on that computer to add it back.")
      }
      .alert("That didn't work", isPresented: hasProblem) {
      } message: {
        Text(attempt.problem ?? "")
      }
      .sheet(isPresented: shows(.details)) { MachineDetails(machine: machine) }
      .onChange(of: action) { if action == .rename { name = machine.name } }
  }

  private var hasProblem: Binding<Bool> {
    Binding {
      attempt.problem != nil
    } set: {
      if !$0 { attempt.problem = nil }
    }
  }

  private func shows(_ wanted: MachineAction) -> Binding<Bool> {
    Binding {
      action == wanted
    } set: {
      if !$0, action == wanted { action = nil }
    }
  }

  private func rename() {
    guard let name = MachineName(name) else { return }
    run { () async throws(ServerFailure) in try await list.rename(machine, to: name) }
  }

  private func run(_ work: @escaping () async throws(ServerFailure) -> Void) {
    attempt.run(explaining: \ServerFailure.explanation, work)
  }
}
