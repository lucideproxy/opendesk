import Foundation

@MainActor
public protocol RouteMemory: AnyObject {
  func recall(for machineId: Identifier, at now: Date) -> Route?
  func remember(_ route: Route, for machineId: Identifier, at now: Date)
}

@MainActor
public final class SavedRoutes: RouteMemory {
  static let lifetime: TimeInterval = 600

  private let defaults: UserDefaults

  public init(defaults: UserDefaults = .standard) {
    self.defaults = defaults
  }

  public func recall(for machineId: Identifier, at now: Date) -> Route? {
    guard let saved = defaults.dictionary(forKey: Self.key(machineId)),
      let name = saved["route"] as? String, let savedAt = saved["at"] as? TimeInterval,
      (0..<Self.lifetime).contains(now.timeIntervalSince1970 - savedAt)
    else { return nil }
    return Route(rawValue: name)
  }

  public func remember(_ route: Route, for machineId: Identifier, at now: Date) {
    defaults.set(
      ["route": route.rawValue, "at": now.timeIntervalSince1970],
      forKey: Self.key(machineId))
  }

  private static func key(_ machineId: Identifier) -> String { "route.\(machineId.text)" }
}

func orderRoutes(_ offered: [Route], startingWith lastWorking: Route?) -> [Route] {
  var ordered: [Route] = []
  for route in offered where !ordered.contains(route) { ordered.append(route) }
  guard let lastWorking, ordered.contains(lastWorking) else { return ordered }
  return [lastWorking] + ordered.filter { $0 != lastWorking }
}
