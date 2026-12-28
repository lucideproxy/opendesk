import Foundation

enum AppFacts {
  static let identifier = Bundle.main.bundleIdentifier ?? "dev.opendesk.ios"

  static var presetServer: String? {
    let preset = Bundle.main.object(forInfoDictionaryKey: "OpenDeskServer") as? String
    return preset.flatMap { $0.isEmpty ? nil : $0 }
  }
}
