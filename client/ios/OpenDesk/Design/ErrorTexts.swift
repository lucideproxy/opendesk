import OpenDeskKit

extension ServerFailure {
  var explanation: String {
    switch self {
    case .unreachable: "Can't reach the server. Check your connection and try again."
    case .refused(.rateLimited, _, _): "Too many attempts. Wait a minute, then try again."
    case .refused(_, _, let message?): message
    case .unreadable, .refused: "The server couldn't finish this. Try again in a moment."
    }
  }
}

extension Account.ServerChoiceFailure {
  var explanation: String? {
    switch self {
    case .address(.notAnAddress): "That isn't a server address."
    case .address(.insecure): "The address has to start with https."
    case .server(.unreachable): "Can't reach that server. Check the address and your connection."
    case .server(.unreadable), .server(.refused(.notFound, _, _)):
      "There's no OpenDesk server at that address."
    case .server(let failure): failure.explanation
    case .superseded: nil
    }
  }
}

extension Account.SignInFailure {
  var explanation: String? {
    switch self {
    case .server(let failure): failure.explanation
    case .signupClosed: "Sign-up has closed on this server. Sign in with an existing account."
    case .storage: "The sign-in couldn't be stored safely. Unlock this device and try again."
    case .superseded: nil
    }
  }
}
