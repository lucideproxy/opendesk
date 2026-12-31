import Foundation
import Observation

@MainActor
@Observable
public final class DeviceList {
  public private(set) var devices: [SignedInDevice]?
  public private(set) var failure: ServerFailure?
  @ObservationIgnored private let account: Account

  public init(account: Account) {
    self.account = account
  }

  public func isThisDevice(_ device: SignedInDevice) -> Bool {
    device.key == account.deviceKey
  }

  public func refresh() async {
    do throws(ServerFailure) {
      try await registerUnlessFull()
      devices = try await account.perform { client throws(ServerFailure) in
        try await client.devices()
      }
      failure = nil
    } catch {
      if !Task.isCancelled { failure = error }
    }
  }

  public func remove(_ device: SignedInDevice) async throws(ServerFailure) {
    if isThisDevice(device) {
      try await account.signOut()
      return
    }
    try await account.perform { client throws(ServerFailure) in
      try await client.removeDevice(device.key)
    }
    devices?.removeAll { $0.key == device.key }
    if devices?.contains(where: isThisDevice) == false { await refresh() }
  }

  private func registerUnlessFull() async throws(ServerFailure) {
    do {
      try await account.register()
    } catch {
      guard error.reason == .conflict else { throw error }
    }
  }
}
