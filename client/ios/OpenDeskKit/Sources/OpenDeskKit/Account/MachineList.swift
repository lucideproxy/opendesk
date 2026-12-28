import Foundation
import Observation

@MainActor
@Observable
public final class MachineList {
  public static let refreshInterval = Duration.seconds(10)

  public private(set) var machines: [Machine]?
  public private(set) var failure: ServerFailure?
  @ObservationIgnored private let account: Account

  public init(account: Account) {
    self.account = account
  }

  public func watch() async {
    while !Task.isCancelled {
      await refresh()
      try? await Task.sleep(for: Self.refreshInterval)
    }
  }

  public func refresh() async {
    do throws(ServerFailure) {
      machines = try await account.perform { client throws(ServerFailure) in
        try await client.machines()
      }
      failure = nil
    } catch {
      if !Task.isCancelled { failure = error }
    }
  }

  public func rename(_ machine: Machine, to name: MachineName) async throws(ServerFailure) {
    let renamed = try await account.perform { client throws(ServerFailure) in
      try await client.rename(machine.id, to: name)
    }
    machines = machines?.map { $0.id == renamed.id ? renamed : $0 }
  }

  public func remove(_ machine: Machine) async throws(ServerFailure) {
    try await account.perform { client throws(ServerFailure) in
      try await client.removeMachine(machine.id)
    }
    machines?.removeAll { $0.id == machine.id }
  }

  public func disconnectEveryone(from machine: Machine) async throws(ServerFailure) {
    try await account.perform { client throws(ServerFailure) in
      try await client.endSessions(on: machine.id)
    }
  }
}
