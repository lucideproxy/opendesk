@MainActor
public protocol RemoteInput: AnyObject {
  func send(_ message: ControlToHost)
  func send(_ packet: PointerPacket)
}
