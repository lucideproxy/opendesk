import AVFoundation
import OpenDeskKit
import OpenDeskRTC
import Observation
import Synchronization

@Observable
final class ScreenFeed {
  private(set) var pictureSize: CGSize?
  @ObservationIgnored let layer = AVSampleBufferDisplayLayer()
  @ObservationIgnored private(set) var sink: ScreenSink!

  init() {
    layer.videoGravity = .resize
    layer.preventsDisplaySleepDuringVideoPlayback = true
    sink = ScreenSink(renderer: layer.sampleBufferRenderer) { [weak self] size in
      Task { @MainActor in self?.pictureSize = size }
    }
  }

  func startOver() {
    pictureSize = nil
    sink.startOver()
  }
}

nonisolated final class ScreenSink: PictureSink {
  private struct State {
    var size = CGSize.zero
    var format: CMVideoFormatDescription?
  }

  private struct Renderer: @unchecked Sendable {
    let base: AVSampleBufferVideoRenderer
  }

  private let renderer: Renderer
  private let onResize: @Sendable (CGSize) -> Void
  private let state = Mutex(State())

  init(renderer: AVSampleBufferVideoRenderer, onResize: @escaping @Sendable (CGSize) -> Void) {
    self.renderer = Renderer(base: renderer)
    self.onResize = onResize
  }

  func startOver() {
    state.withLock { $0 = State() }
    renderer.base.flush(removingDisplayedImage: true)
  }

  func show(_ picture: VideoPicture) {
    let pixels = picture.pixels
    let size = CGSize(
      width: CVPixelBufferGetWidth(pixels), height: CVPixelBufferGetHeight(pixels))
    let (format, isResized) = state.withLock { state in
      if let known = state.format,
        CMVideoFormatDescriptionMatchesImageBuffer(known, imageBuffer: pixels)
      {
        return (Format(base: known), false)
      }
      CMVideoFormatDescriptionCreateForImageBuffer(
        allocator: nil, imageBuffer: pixels, formatDescriptionOut: &state.format)
      defer { state.size = size }
      return (Format(base: state.format), state.size != size)
    }
    guard let format = format.base, let sample = Self.sample(of: pixels, format) else { return }
    if renderer.base.status == .failed || renderer.base.requiresFlushToResumeDecoding {
      renderer.base.flush()
    }
    renderer.base.enqueue(sample)
    if isResized { onResize(size) }
  }

  private struct Format: @unchecked Sendable {
    let base: CMVideoFormatDescription?
  }

  private static func sample(of pixels: CVPixelBuffer, _ format: CMVideoFormatDescription)
    -> CMSampleBuffer?
  {
    var timing = CMSampleTimingInfo(
      duration: .invalid, presentationTimeStamp: CMClockGetTime(CMClockGetHostTimeClock()),
      decodeTimeStamp: .invalid)
    var sample: CMSampleBuffer?
    CMSampleBufferCreateReadyWithImageBuffer(
      allocator: nil, imageBuffer: pixels, formatDescription: format, sampleTiming: &timing,
      sampleBufferOut: &sample)
    guard let sample,
      let attachments = CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: true)
        as? [NSMutableDictionary]
    else { return nil }
    attachments.first?[kCMSampleAttachmentKey_DisplayImmediately] = true
    return sample
  }
}
