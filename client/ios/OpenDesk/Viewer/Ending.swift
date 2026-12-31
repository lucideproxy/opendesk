import OpenDeskKit

struct Ending: Equatable {
  let title: String
  let detail: String
  var retry: String? = "Try again"

  init(_ title: String, _ detail: String, retry: String? = "Try again") {
    self.title = title
    self.detail = detail
    self.retry = retry
  }

  init?(_ state: SessionState, problem: ServerFailure?, machine: Machine) {
    if let problem {
      self.init("Couldn't reach \(machine.name)", problem.explanation)
    } else if case .closed(.failed(let failure)) = state {
      self.init(failure, machine: machine)
    } else {
      return nil
    }
  }

  init(_ failure: SessionFailure, machine: Machine) {
    let name = machine.name
    switch failure {
    case .accessRemoved:
      self.init(
        "You were disconnected", "Someone ended your session with \(name).", retry: "Reconnect")
    case .hostOffline:
      self.init("\(name) is offline", "Check that it's powered on, awake and running OpenDesk.")
    case .hostUnknown:
      self.init("\(name) was removed", "Sign in again on that computer to add it back.", retry: nil)
    case .routesFailed:
      self.init("Couldn't reach \(name)", "A firewall on either side may be blocking it.")
    case .connectionLost:
      self.init(
        "Connection lost", "The link to \(name) dropped and didn't come back.", retry: "Reconnect")
    case .tampered:
      self.init(
        "Security check failed",
        "The connection didn't prove it reached \(name), so it was closed. Something in between may have changed it. Try again from a network you trust."
      )
    case .unauthorized:
      self.init("This \(DeviceName.kind) lost access", "Sign out, then sign in again.", retry: nil)
    case .busy:
      self.init("\(name) is in use", "Someone else is connected.")
    case .replaced:
      self.init(
        "Moved to another device", "You connected to \(name) from somewhere else.",
        retry: "Use it here")
    case .hostStopped:
      self.init(
        "\(name) ended the session", "Someone disconnected you there, or OpenDesk was closed.",
        retry: "Reconnect")
    case .captureUnavailable:
      self.init(
        "\(name) can't share its screen",
        machine.platform == .macos
          ? "Allow screen recording for OpenDesk there, then try again."
          : "Check OpenDesk there, then try again.")
    case .unsupportedCodec:
      self.init(
        "No picture", "This \(DeviceName.kind) can't play the video from \(name).", retry: nil)
    case .grantFailed:
      self.init("Couldn't sign the request", "Sign out, then sign in again.")
    case .serverUnreachable:
      self.init("Can't reach the server", "Check your internet connection, then try again.")
    case .serverError:
      self.init("The server had a problem", "Try again in a moment.")
    case .rateLimited:
      self.init("Too many attempts", "Wait a minute, then try again.")
    case .internal:
      self.init("Something went wrong", "The session stopped unexpectedly.")
    }
  }
}
