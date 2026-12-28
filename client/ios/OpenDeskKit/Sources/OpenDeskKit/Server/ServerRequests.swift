import Foundation

extension ServerClient {
  private struct SessionAnswer: Decodable {
    struct Session: Decodable {
      let id: String
    }

    struct User: Decodable {
      let id: String
      let email: String
    }

    let session: Session
    let user: User
  }

  private struct PasswordChange: Encodable {
    let currentPassword: String
    let newPassword: String
    let revokeOtherSessions = true
  }

  func configuration() async throws(ServerFailure) -> ServerConfiguration {
    try await get("/api/config")
  }

  func currentLogin() async throws(ServerFailure) -> Login? {
    let answer: SessionAnswer? = try await get("/api/auth/get-session")
    return answer.map {
      Login(sessionId: $0.session.id, userId: $0.user.id, email: $0.user.email)
    }
  }

  func signIn(email: String, password: String) async throws(ServerFailure) {
    try await post("/api/auth/sign-in/email", ["email": email, "password": password])
  }

  func signUp(name: String, email: String, password: String) async throws(ServerFailure) {
    try await post(
      "/api/auth/sign-up/email", ["name": name, "email": email, "password": password])
  }

  func signOut() async throws(ServerFailure) {
    try await post("/api/auth/sign-out", [String: String]())
  }

  func changePassword(from current: String, to new: String) async throws(ServerFailure) {
    try await post(
      "/api/auth/change-password", PasswordChange(currentPassword: current, newPassword: new))
  }

  func requestPasswordReset(email: String) async throws(ServerFailure) {
    try await post("/api/auth/request-password-reset", ["email": email])
  }

  func sendConfirmation(email: String) async throws(ServerFailure) {
    try await post("/api/auth/send-verification-email", ["email": email])
  }

  func machines() async throws(ServerFailure) -> [Machine] {
    try await get("/api/machines")
  }

  func rename(_ id: Identifier, to name: MachineName) async throws(ServerFailure) -> Machine {
    try await patch("/api/machines/\(id)", ["name": name.text])
  }

  func removeMachine(_ id: Identifier) async throws(ServerFailure) {
    try await delete("/api/machines/\(id)")
  }

  func endSessions(on id: Identifier) async throws(ServerFailure) {
    try await delete("/api/machines/\(id)/sessions")
  }

  func devices() async throws(ServerFailure) -> [SignedInDevice] {
    try await get("/api/devices")
  }

  func register(proof: String, label: String) async throws(ServerFailure) {
    try await post("/api/devices", ["proof": proof, "label": label])
  }

  func removeDevice(_ key: PublicKey) async throws(ServerFailure) {
    try await delete("/api/devices/\(key)")
  }
}
