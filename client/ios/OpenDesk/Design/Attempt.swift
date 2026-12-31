import Observation

@Observable
final class Attempt {
  private(set) var isRunning = false
  var problem: String?

  func run<Failure: Error>(
    explaining explain: @escaping (Failure) -> String?,
    _ work: @escaping () async throws(Failure) -> Void
  ) {
    guard !isRunning else { return }
    isRunning = true
    problem = nil
    Task {
      do throws(Failure) {
        try await work()
      } catch {
        problem = explain(error)
      }
      isRunning = false
    }
  }
}
