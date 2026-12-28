import UIKit

final class BackgroundAllowance {
  private var token = UIBackgroundTaskIdentifier.invalid

  init(onExpiry: @escaping @MainActor () -> Void) {
    token = UIApplication.shared.beginBackgroundTask { [weak self] in
      onExpiry()
      self?.end()
    }
  }

  func end() {
    guard token != .invalid else { return }
    UIApplication.shared.endBackgroundTask(token)
    token = .invalid
  }
}
