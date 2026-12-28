import Observation
import OpenDeskKit
import OpenDeskRTC
import UIKit

@Observable
final class Viewer {
  private static let secondsKeptInBackground = 10.0

  let machine: Machine
  let session: ViewerSession
  let screen = ScreenFeed()
  let preferences = ViewerPreferences()
  private(set) var problem: ServerFailure?
  private(set) var isPreparing = false
  @ObservationIgnored private let account: Account
  @ObservationIgnored private var hasLeft = false
  @ObservationIgnored private var background: Task<Void, Never>?

  init?(machine: Machine, account: Account) {
    guard let host = account.sessionHost(for: machine) else { return nil }
    self.machine = machine
    self.account = account
    let sink = screen.sink!
    let environment = SessionEnvironment(
      openSocket: { WebSocketSignaling(url: $0, grant: $1) },
      makeTransport: { WebRTCEngine.shared.makePeer($0, showing: sink) },
      codecs: WebRTCEngine.shared.codecs, routes: SavedRoutes(), scheduler: SystemScheduler(),
      ticker: DisplayTicker())
    session = ViewerSession(
      host: host, settings: preferences.quality.settings, environment: environment
    ) { try account.grant(for: machine.id, viewerKey: $0) }
    session.control.pointerMode = preferences.pointerMode
  }

  var pointerMode: PointerMode {
    get { preferences.pointerMode }
    set {
      preferences.pointerMode = newValue
      session.control.pointerMode = newValue
    }
  }

  var quality: StreamQuality {
    get { preferences.quality }
    set {
      preferences.quality = newValue
      session.settings = newValue.settings
    }
  }

  func connect() async {
    hasLeft = false
    guard !isPreparing else { return }
    isPreparing = true
    problem = nil
    defer { isPreparing = false }
    screen.startOver()
    do {
      try await account.register()
      if !hasLeft { session.start() }
    } catch {
      problem = error
    }
  }

  func leave() {
    hasLeft = true
    session.leave()
  }

  func checkSignIn() async {
    if case .closed(.failed(let failure)) = session.state, failure.mayBeSignedOut {
      await account.confirmSession()
    }
  }

  func enterBackground() {
    session.control.release()
    background?.cancel()
    let session = session
    let allowance = BackgroundAllowance { session.pause() }
    background = Task {
      try? await Task.sleep(for: .seconds(Self.secondsKeptInBackground))
      if !Task.isCancelled {
        session.pause()
        try? await Task.sleep(for: .milliseconds(500))
      }
      allowance.end()
    }
  }

  func returnToForeground() {
    background?.cancel()
    background = nil
    session.resume()
  }
}
