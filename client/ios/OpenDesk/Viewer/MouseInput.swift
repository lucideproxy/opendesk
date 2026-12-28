import OpenDeskKit
import UIKit

final class MouseInput: NSObject, UIPointerInteractionDelegate {
  private static let buttons: [(UIEvent.ButtonMask, MouseButton)] = [
    (.primary, .left), (.secondary, .right), (.button(3), .middle), (.button(4), .back),
    (.button(5), .forward),
  ]

  private let control: RemoteControl
  private var held: [MouseButton] = []

  init(control: RemoteControl) {
    self.control = control
  }

  func attach(to view: UIView) {
    view.addGestureRecognizer(UIHoverGestureRecognizer(target: self, action: #selector(hover)))
    view.addGestureRecognizer(scroller(.continuous, #selector(swipe)))
    view.addGestureRecognizer(scroller(.discrete, #selector(turn)))
    view.addInteraction(UIPointerInteraction(delegate: self))
  }

  func press(_ touch: UITouch, _ event: UIEvent?, in view: UIView) -> Bool {
    guard touch.type == .indirectPointer else { return false }
    follow(event?.buttonMask ?? .primary, at: touch.location(in: view))
    return true
  }

  func drag(_ touch: UITouch, _ event: UIEvent?, in view: UIView) -> Bool {
    guard touch.type == .indirectPointer else { return false }
    let point = touch.location(in: view)
    control.hover(at: point)
    follow(event?.buttonMask ?? .primary, at: point)
    return true
  }

  func lift(_ touch: UITouch, in view: UIView) -> Bool {
    guard touch.type == .indirectPointer else { return false }
    follow([], at: touch.location(in: view))
    return true
  }

  func forgetHeld() {
    held.removeAll()
  }

  func pointerInteraction(_ interaction: UIPointerInteraction, styleFor region: UIPointerRegion)
    -> UIPointerStyle?
  {
    control.drawnCursor == nil ? nil : .hidden()
  }

  private func follow(_ mask: UIEvent.ButtonMask, at point: CGPoint) {
    let pressed = Self.buttons.filter { mask.contains($0.0) }.map(\.1)
    for button in held where !pressed.contains(button) { control.release(button, at: point) }
    for button in pressed where !held.contains(button) { control.press(button, at: point) }
    held = pressed
  }

  private func scroller(_ types: UIScrollTypeMask, _ action: Selector) -> UIPanGestureRecognizer {
    let scroller = UIPanGestureRecognizer(target: self, action: action)
    scroller.allowedScrollTypesMask = types
    scroller.allowedTouchTypes = []
    return scroller
  }

  @objc private func hover(_ recognizer: UIHoverGestureRecognizer) {
    guard recognizer.state == .began || recognizer.state == .changed else { return }
    control.hover(at: recognizer.location(in: recognizer.view))
  }

  @objc private func swipe(_ recognizer: UIPanGestureRecognizer) {
    let now = ProcessInfo.processInfo.systemUptime
    switch recognizer.state {
    case .began, .changed:
      if recognizer.state == .began { control.stopWheel() }
      control.swipeWheel(by: takeTranslation(of: recognizer), at: now)
    case .ended: control.letGoOfWheel(at: now)
    default: control.stopWheel()
    }
  }

  @objc private func turn(_ recognizer: UIPanGestureRecognizer) {
    guard recognizer.state == .began || recognizer.state == .changed else { return }
    control.turnWheel(by: takeTranslation(of: recognizer))
  }

  private func takeTranslation(of recognizer: UIPanGestureRecognizer) -> CGVector {
    let translation = recognizer.translation(in: recognizer.view)
    recognizer.setTranslation(.zero, in: recognizer.view)
    return CGVector(dx: -translation.x, dy: -translation.y)
  }
}
