import Foundation
import Observation
import OpenDeskKit

@Observable
final class ViewerPreferences {
  private struct Saved: Codable {
    var pointerMode = PointerMode.touch.rawValue
    var quality = StreamQuality()
    var showsStats = false
  }

  private static let key = "viewer"

  var pointerMode: PointerMode { didSet { save() } }
  var quality: StreamQuality { didSet { save() } }
  var showsStats: Bool { didSet { save() } }

  @ObservationIgnored private let defaults: UserDefaults

  init(defaults: UserDefaults = .standard) {
    self.defaults = defaults
    let saved =
      defaults.data(forKey: Self.key)
      .flatMap { try? JSONDecoder().decode(Saved.self, from: $0) } ?? Saved()
    pointerMode = PointerMode(rawValue: saved.pointerMode) ?? .touch
    quality = saved.quality
    showsStats = saved.showsStats
  }

  private func save() {
    let saved = Saved(
      pointerMode: pointerMode.rawValue, quality: quality, showsStats: showsStats)
    defaults.set(try? JSONEncoder().encode(saved), forKey: Self.key)
  }
}
