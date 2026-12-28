import OpenDeskKit
import UIKit

final class RemoteSurfaceView: UIView {
  var onTypingEnded: () -> Void = {}
  var pictureSize = CGSize.zero { didSet { if pictureSize != oldValue { setNeedsLayout() } } }
  var keyRowRoom: CGFloat = 0 { didSet { if keyRowRoom != oldValue { setNeedsLayout() } } }

  private let session: ViewerSession
  private let screen: ScreenFeed
  private let cursor = CursorPicture()
  private let typing: TypingField
  private let mouse: MouseInput
  private let keyboardEdge = UIView()
  private let holdFeedback = UIImpactFeedbackGenerator(style: .medium)
  private var isTyping = false

  private var control: RemoteControl { session.control }

  init(viewer: Viewer) {
    session = viewer.session
    screen = viewer.screen
    typing = TypingField(control: viewer.session.control)
    mouse = MouseInput(control: viewer.session.control)
    super.init(frame: .zero)
    backgroundColor = .black
    isMultipleTouchEnabled = true
    clipsToBounds = true
    layer.addSublayer(screen.layer)
    layer.addSublayer(cursor.layer)
    mouse.attach(to: self)
    watchKeyboard()
    control.onChange = { [weak self] in self?.placeLayers() }
    control.onHold = { [weak self] in self?.holdFeedback.impactOccurred() }
    typing.onEnd = { [weak self] in self?.finishTyping() }
    isAccessibilityElement = true
    accessibilityLabel = "The screen of \(viewer.machine.name)"
    accessibilityTraits = [.allowsDirectInteraction, .updatesFrequently]
  }

  required init?(coder: NSCoder) { nil }

  override var canBecomeFirstResponder: Bool { true }

  override func didMoveToWindow() {
    super.didMoveToWindow()
    if window != nil, !isTyping { becomeFirstResponder() }
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    let resting = bounds.inset(by: safeAreaInsets)
    var visible = resting
    if isTyping {
      let top = keyboardLayoutGuide.layoutFrame.minY
      visible.size.height = max(min(resting.maxY, top - keyRowRoom) - resting.minY, 1)
    }
    control.layOut(picture: pictureSize, restingRoom: resting, visibleRoom: visible)
    session.fitMonitor(to: resting.size)
  }

  func setTyping(_ wanted: Bool) {
    guard wanted != isTyping else { return }
    isTyping = wanted
    if wanted {
      addSubview(typing)
      typing.becomeFirstResponder()
    } else {
      listenToKeys()
    }
    setNeedsLayout()
  }

  private func finishTyping() {
    guard isTyping else { return }
    isTyping = false
    setNeedsLayout()
    onTypingEnded()
    Task { if !isTyping { listenToKeys() } }
  }

  private func listenToKeys() {
    control.screenKeyboard.letGoOfModifiers()
    if window != nil { becomeFirstResponder() }
    typing.removeFromSuperview()
  }

  private func watchKeyboard() {
    keyboardEdge.isUserInteractionEnabled = false
    keyboardEdge.translatesAutoresizingMaskIntoConstraints = false
    addSubview(keyboardEdge)
    NSLayoutConstraint.activate([
      keyboardEdge.topAnchor.constraint(equalTo: topAnchor),
      keyboardEdge.leadingAnchor.constraint(equalTo: leadingAnchor),
      keyboardEdge.widthAnchor.constraint(equalToConstant: 0),
      keyboardEdge.bottomAnchor.constraint(equalTo: keyboardLayoutGuide.topAnchor),
    ])
  }

  private func placeLayers() {
    CATransaction.begin()
    let animation = UIView.inheritedAnimationDuration
    if animation > 0 {
      CATransaction.setAnimationDuration(animation)
    } else {
      CATransaction.setDisableActions(true)
    }
    screen.layer.frame = control.placement.frame
    cursor.draw(control.drawnCursor, over: control.placement.frame)
    CATransaction.commit()
  }

  override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
    if !isTyping, !isFirstResponder { becomeFirstResponder() }
    for touch in touches where !mouse.press(touch, event, in: self) {
      control.touch(finger(touch), at: touch.timestamp)
    }
  }

  override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
    for touch in touches where !mouse.drag(touch, event, in: self) {
      control.slide(finger(touch), at: touch.timestamp)
    }
  }

  override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
    for touch in touches where !mouse.lift(touch, in: self) {
      control.lift(finger(touch), at: touch.timestamp)
    }
  }

  override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
    control.release()
    mouse.forgetHeld()
  }

  override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
    let unknown = presses.filter { !control.hardwareKeyboard.press($0) }
    if !unknown.isEmpty { super.pressesBegan(unknown, with: event) }
  }

  override func pressesEnded(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
    let unknown = presses.filter { !control.hardwareKeyboard.lift($0) }
    if !unknown.isEmpty { super.pressesEnded(unknown, with: event) }
  }

  override func pressesCancelled(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
    pressesEnded(presses, with: event)
  }

  private func finger(_ touch: UITouch) -> Finger {
    Finger(id: touch.hash, position: touch.location(in: self))
  }
}
