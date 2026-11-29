// Snag macOS native helper.
//
// One small binary does all the work AppKit/ScreenCaptureKit/VideoToolbox require:
//   capture   SCK display -> VideoToolbox -> framed Annex-B + AAC samples on stdout
//   probe     report VideoToolbox encoder availability
//   permissions / request-screen / request-mic   TCC state and requests
//   trash / copyfiles / copytext                 Finder + NSPasteboard utilities
//   selftest  encode synthetic frames (no screen permission needed)
//
// Wire format on stdout (all integers big-endian):
//   magic "SNAG1\n"
//   repeating frames: [u8 kind][u8 flags][u16 reserved][i64 pts@90kHz][u32 len][len bytes]
//   kind 1 = video (flags bit0 = keyframe), 2 = audio (game/system),
//         3 = audio (mic), 4 = JSON event
// No file I/O, no network, no reads of the captured pixels on the CPU: SCK
// delivers IOSurface-backed CVPixelBuffers which go straight into VT.

import Foundation
import CoreMedia
import CoreVideo
import VideoToolbox
import ScreenCaptureKit
import AppKit
import AudioToolbox
import CoreAudio
import AVFoundation
import Security

// MARK: - Output framing

final class FrameWriter {
    private let handle = FileHandle.standardOutput
    private let lock = NSLock()
    private let started = Date()
    private var anchorDate: Date?
    private var anchorMedia: Double?
    private var anchorTicks: Int64 = 0

    private func ticksLocked() -> Int64 {
        if let anchored = anchorDate {
            return anchorTicks + Int64(max(0, Date().timeIntervalSince(anchored)) * 90000)
        }
        return Int64(max(0, Date().timeIntervalSince(started)) * 90000)
    }

    /// Wall-clock fallback for audio paths that do not carry a sample PTS.
    func ticks() -> Int64 {
        lock.lock()
        defer { lock.unlock() }
        return ticksLocked()
    }

    /// Rebase an SCK/VT sample timestamp onto the same relative 90 kHz clock
    /// used by ticks(), anchoring on the first sample seen. Video and audio
    /// then share one monotonic timeline instead of using callback wall time.
    func ticks(_ cm: CMTime) -> Int64 {
        guard cm.isValid, !cm.isIndefinite else { return ticks() }
        let seconds = cm.seconds
        lock.lock()
        defer { lock.unlock() }
        if anchorMedia == nil {
            anchorMedia = seconds
            anchorDate = Date()
            anchorTicks = Int64(max(0, Date().timeIntervalSince(started)) * 90000)
        }
        return anchorTicks + Int64(max(0, seconds - anchorMedia!) * 90000)
    }

    func start() {
        lock.lock()
        handle.write(Data("SNAG1\n".utf8))
        lock.unlock()
    }

    func event(_ object: [String: Any]) {
        guard let data = try? JSONSerialization.data(withJSONObject: object, options: []) else { return }
        write(kind: 4, flags: 0, pts: 0, payload: data)
    }

    func video(_ data: Data, pts: Int64, keyframe: Bool) {
        write(kind: 1, flags: keyframe ? 1 : 0, pts: pts, payload: data)
    }

    func audio(_ data: Data, pts: Int64, mic: Bool) {
        write(kind: mic ? 3 : 2, flags: 0, pts: pts, payload: data)
    }

    private func write(kind: UInt8, flags: UInt8, pts: Int64, payload: Data) {
        var header = Data()
        header.append(kind)
        header.append(flags)
        header.append(contentsOf: [0, 0])
        var p = pts.bigEndian
        withUnsafeBytes(of: &p) { header.append(contentsOf: $0) }
        var n = UInt32(payload.count).bigEndian
        withUnsafeBytes(of: &n) { header.append(contentsOf: $0) }
        lock.lock()
        handle.write(header)
        handle.write(payload)
        lock.unlock()
    }
}

// MARK: - AAC encoder (AudioToolbox -> ADTS frames)

final class AACEncoder {
    private var converter: AudioConverterRef?
    private var input: [Float] = []
    private var maxPacket: UInt32 = 0
    let channels: UInt32
    let rate: Double
    private let bitrate: UInt32
    // The encode callback runs synchronously inside FillComplexBuffer and also
    // touches input, so the lock must be recursive for that same-thread reentry.
    private let lock = NSRecursiveLock()

    init?(rate: Double = 48000, channels: UInt32 = 2, bitrate: UInt32 = 160000) {
        self.rate = rate
        self.channels = channels
        self.bitrate = bitrate
        var src = AudioStreamBasicDescription(mSampleRate: rate,
            mFormatID: kAudioFormatLinearPCM,
            mFormatFlags: kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked,
            mBytesPerPacket: UInt32(4 * channels), mFramesPerPacket: 1,
            mBytesPerFrame: UInt32(4 * channels), mChannelsPerFrame: channels,
            mBitsPerChannel: 32, mReserved: 0)
        var dst = AudioStreamBasicDescription(mSampleRate: rate,
            mFormatID: kAudioFormatMPEG4AAC, mFormatFlags: 0,
            mBytesPerPacket: 0, mFramesPerPacket: 1024,
            mBytesPerFrame: 0, mChannelsPerFrame: channels, mBitsPerChannel: 0, mReserved: 0)
        guard AudioConverterNew(&src, &dst, &converter) == noErr, converter != nil else { return nil }
        var br = bitrate
        AudioConverterSetProperty(converter!, kAudioConverterEncodeBitRate,
                                  UInt32(MemoryLayout<UInt32>.size), &br)
        var size: UInt32 = 0
        var writable = UInt32(MemoryLayout<UInt32>.size)
        _ = AudioConverterGetProperty(converter!, kAudioConverterPropertyMaximumOutputPacketSize,
                                      &writable, &size)
        maxPacket = size
    }

    deinit {
        if let c = converter { AudioConverterDispose(c) }
    }

    /// Append interleaved float samples; returns complete ADTS-framed AAC packets.
    func encode(_ samples: [Float], pts: Int64) -> Data {
        lock.lock()
        defer { lock.unlock() }
        input.append(contentsOf: samples)
        var out = Data()
        let opaque = Unmanaged.passUnretained(self).toOpaque()
        while input.count >= 1024 * Int(channels) {
            var packets: UInt32 = 1
            let capacity = Int(maxPacket) + 8
            let buffer = UnsafeMutablePointer<UInt8>.allocate(capacity: capacity)
            defer { buffer.deallocate() }
            var list = AudioBufferList(mNumberBuffers: 1,
                mBuffers: AudioBuffer(mNumberChannels: channels,
                                      mDataByteSize: UInt32(capacity), mData: buffer))
            let status = withUnsafeMutablePointer(to: &list) { listPtr in
                AudioConverterFillComplexBuffer(converter!, { _, packetSize, ioData, _, userData in
                    let state: AACEncoder = Unmanaged<AACEncoder>.fromOpaque(userData!).takeUnretainedValue()
                    let data = ioData.pointee.mBuffers.mData!
                    let want = Int(packetSize.pointee) * Int(state.channels)
                    let take = min(want, state.input.count)
                    data.copyMemory(from: state.input, byteCount: take * MemoryLayout<Float>.size)
                    state.input.removeFirst(take)
                    ioData.pointee.mBuffers.mDataByteSize = UInt32(take * MemoryLayout<Float>.size)
                    return take == 0 ? 1 : noErr
                }, opaque, &packets, listPtr, nil)
            }
            if status != noErr { break }
            let packet = Data(bytes: buffer, count: Int(list.mBuffers.mDataByteSize))
            if packet.isEmpty { continue }
            out.append(adts(packet))
        }
        return out
    }

    /// AAC-LC ADTS header. 48 kHz indices: 3 (48k), 4 (44.1k), 6 (32k).
    private func adts(_ packet: Data) -> Data {
        let index: UInt8
        switch Int(rate) {
        case 48000: index = 3
        case 44100: index = 4
        case 32000: index = 6
        default: index = 3
        }
        let profile: UInt8 = 1             // AAC LC (object type 2)
        let channelConfig: UInt8 = UInt8(channels)
        let length = packet.count + 7
        let h: [UInt8] = [
            0xff, 0xf1,                                          // syncword, MPEG4, no CRC
            (profile << 6) | (index << 2) | ((channelConfig >> 2) & 0x01),
            ((channelConfig & 0x03) << 6) | UInt8((length >> 11) & 0x03),
            UInt8((length >> 3) & 0xff),
            UInt8((length & 0x07) << 5) | 0x1f,
            0xfc,
        ]
        var out = Data(h)
        out.append(packet)
        return out
    }
}

// MARK: - Annex-B conversion for VideoToolbox output

/// VideoToolbox emits length-prefixed (AVCC/HEVCC) samples. MPEG-TS needs
/// Annex-B start codes, and key frames need their parameter sets in-band.
func annexB(_ buffer: CMSampleBuffer, codec: CMVideoCodecType, forceParams: Bool) -> Data? {
    guard let block = CMSampleBufferGetDataBuffer(buffer) else { return nil }
    var length: Int = 0
    var pointer: UnsafeMutablePointer<Int8>?
    guard CMBlockBufferGetDataPointer(block, atOffset: 0, lengthAtOffsetOut: nil,
                                      totalLengthOut: &length, dataPointerOut: &pointer) == noErr,
          let raw = pointer, length >= 4 else { return nil }
    let bytes = UnsafeRawPointer(raw)
    var out = Data()
    out.reserveCapacity(length + 128)

    func parameterSets(_ desc: CMVideoFormatDescription?) -> [Data] {
        guard let desc = desc else { return [] }
        var result: [Data] = []
        if codec == kCMVideoCodecType_H264 {
            for i in 0..<2 {
                var count: Int = 0, ptr: UnsafePointer<UInt8>? = nil
                guard CMVideoFormatDescriptionGetH264ParameterSetAtIndex(desc, parameterSetIndex: i,
                        parameterSetPointerOut: &ptr, parameterSetSizeOut: &count,
                        parameterSetCountOut: nil, nalUnitHeaderLengthOut: nil) == noErr,
                      let p = ptr else { continue }
                result.append(Data(bytes: p, count: count))
            }
        } else {
            for i in 0..<3 {
                var count: Int = 0, ptr: UnsafePointer<UInt8>? = nil
                guard CMVideoFormatDescriptionGetHEVCParameterSetAtIndex(desc, parameterSetIndex: i,
                        parameterSetPointerOut: &ptr, parameterSetSizeOut: &count,
                        parameterSetCountOut: nil, nalUnitHeaderLengthOut: nil) == noErr,
                      let p = ptr else { continue }
                result.append(Data(bytes: p, count: count))
            }
        }
        return result
    }

    if forceParams, let desc = CMSampleBufferGetFormatDescription(buffer) {
        for set in parameterSets(desc) {
            out.append(contentsOf: [0, 0, 0, 1])
            out.append(set)
        }
    }

    var offset = 0
    while offset + 4 <= length {
        var n: UInt32 = 0
        memcpy(&n, bytes.advanced(by: offset), 4)
        let size = Int(n.bigEndian)
        guard size > 0, offset + 4 + size <= length else { break }
        out.append(contentsOf: [0, 0, 0, 1])
        out.append(bytes.advanced(by: offset + 4).assumingMemoryBound(to: UInt8.self), count: size)
        offset += 4 + size
    }
    return out
}

// VTEncodeInfoFlags has no Swift keyframe member; the sample attachment does.
func isKeyframe(_ sample: CMSampleBuffer) -> Bool {
    guard let attachments = CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: false)
            as? [[String: Any]],
          let first = attachments.first else { return false }
    let notSync = first[kCMSampleAttachmentKey_NotSync as String] as? Bool ?? false
    return !notSync
}

// MARK: - VideoToolbox encoder

final class VTEncoder {
    private var session: VTCompressionSession?
    private let writer: FrameWriter
    private let queue: DispatchQueue
    private let codec: CMVideoCodecType
    private var firstFrame = true
    private(set) var encoderID = ""
    private(set) var hardware = false

    init?(writer: FrameWriter, width: Int, height: Int, fps: Int, bitrateKbps: Int,
          hevc: Bool, profile: String = "", queue: DispatchQueue) {
        self.writer = writer
        self.queue = queue
        self.codec = hevc ? kCMVideoCodecType_HEVC : kCMVideoCodecType_H264
        let spec: [CFString: Any] = [
            kVTVideoEncoderSpecification_EnableHardwareAcceleratedVideoEncoder: true,
            kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder: true,
        ]
        var s: VTCompressionSession?
        let status = VTCompressionSessionCreate(
            allocator: nil, width: Int32(width), height: Int32(height), codecType: codec,
            encoderSpecification: spec as CFDictionary,
            imageBufferAttributes: [
                kCVPixelBufferPixelFormatTypeKey: kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange,
                kCVPixelBufferWidthKey: width, kCVPixelBufferHeightKey: height,
            ] as CFDictionary,
            compressedDataAllocator: nil,
            outputCallback: nil, refcon: nil,
            compressionSessionOut: &s)
        guard status == noErr, let session = s else {
            fputs("VideoToolbox session failed: \(status)\n", stderr)
            return nil
        }
        self.session = session
        VTSessionSetProperty(session, key: kVTCompressionPropertyKey_RealTime, value: kCFBooleanTrue)
        VTSessionSetProperty(session, key: kVTCompressionPropertyKey_AllowFrameReordering,
                             value: kCFBooleanFalse)
        VTSessionSetProperty(session, key: kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration,
                             value: NSNumber(value: 1.0))
        VTSessionSetProperty(session, key: kVTCompressionPropertyKey_ExpectedFrameRate,
                             value: NSNumber(value: fps))
        VTSessionSetProperty(session, key: kVTCompressionPropertyKey_AverageBitRate,
                             value: NSNumber(value: bitrateKbps * 1000))
        if profile == "main10", hevc {
            VTSessionSetProperty(session, key: kVTCompressionPropertyKey_ProfileLevel,
                                 value: kVTProfileLevel_HEVC_Main10_AutoLevel)
        }
        VTCompressionSessionPrepareToEncodeFrames(session)

        var id: CFString?
        var idOut: Unmanaged<CFString>?
        if VTSessionCopyProperty(session, key: kVTCompressionPropertyKey_EncoderID,
                                 allocator: nil, valueOut: &idOut) == noErr {
            id = idOut?.takeRetainedValue()
        }
        encoderID = (id as String?) ?? "unknown"
        var hw: Unmanaged<CFBoolean>?
        if VTSessionCopyProperty(session, key: kVTCompressionPropertyKey_UsingHardwareAcceleratedVideoEncoder,
                                 allocator: nil, valueOut: &hw) == noErr {
            hardware = CFBooleanGetValue(hw!.takeRetainedValue())
        }
        writer.event(["type": "encoder", "name": encoderID, "encoderID": encoderID,
                      "hardware": hardware,
                      "profile": profile,
                      "codec": hevc ? "hevc_videotoolbox" : "h264_videotoolbox"])
    }

    deinit {
        if let s = session { VTCompressionSessionInvalidate(s) }
    }

    func encode(_ pixel: CVPixelBuffer, pts: CMTime) {
        guard let session = session else { return }
        var properties: [CFString: Any]? = nil
        if firstFrame {
            properties = [kVTEncodeFrameOptionKey_ForceKeyFrame: true]
            firstFrame = false
        }
        let status = VTCompressionSessionEncodeFrame(
            session, imageBuffer: pixel, presentationTimeStamp: pts,
            duration: CMTime(value: 1, timescale: 30),
            frameProperties: properties as CFDictionary? ?? [: ] as CFDictionary, infoFlagsOut: nil,
            outputHandler: { [weak self] status, flags, sample in
                guard let self = self else { return }
                self.queue.async {
                    guard status == noErr else {
                        self.writer.event(["type": "error", "message": "encode failed asynchronously: \(status)"])
                        return
                    }
                    guard let sample = sample else { return }
                    self.output(sample, pts: pts, keyframe: isKeyframe(sample))
                }
            })
        if status != noErr {
            writer.event(["type": "error", "message": "encode failed: \(status)"])
        }
    }

    private func output(_ sample: CMSampleBuffer, pts: CMTime, keyframe: Bool) {
        guard let data = annexB(sample, codec: codec, forceParams: keyframe) else { return }
        writer.video(data, pts: writer.ticks(pts), keyframe: keyframe)
    }
}

// MARK: - ScreenCaptureKit capture

@available(macOS 13.0, *)
func shareableContent() async throws -> SCShareableContent {
    try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
}

@available(macOS 13.0, *)
final class Capture: NSObject, SCStreamDelegate, SCStreamOutput {
    private let writer: FrameWriter
    private let options: Options
    private let videoQueue = DispatchQueue(label: "gg.snag.video", qos: .userInitiated)
    private let audioQueue = DispatchQueue(label: "gg.snag.audio", qos: .userInitiated)
    private var stream: SCStream?
    private var encoder: VTEncoder?
    private var gameAudio: AACEncoder?
    private var micAudio: AACEncoder?
    private var micEngine: AVAudioEngine?
    private enum SoundSource { case game, mic }
    private let soundLock = NSLock()
    private var lastGameSound = Date()
    private var lastMicSound = Date()
    private let silenceQueue = DispatchQueue(label: "gg.snag.silence", qos: .utility)
    private var activity: NSObjectProtocol?

    struct Options {
        var width: Int
        var height: Int
        var fps: Int
        var kbps: Int
        var hevc: Bool
        var cursor: Bool
        var display: Int
        var windowID: UInt32
        var profile: String
        var systemAudio: Bool
        var mic: Bool
    }

    init(writer: FrameWriter, options: Options) {
        self.writer = writer
        self.options = options
    }

    private func markSound(_ source: SoundSource) {
        soundLock.lock()
        switch source {
        case .game: lastGameSound = Date()
        case .mic: lastMicSound = Date()
        }
        soundLock.unlock()
    }

    private func soundAge(_ source: SoundSource) -> TimeInterval {
        soundLock.lock()
        defer { soundLock.unlock() }
        switch source {
        case .game: return Date().timeIntervalSince(lastGameSound)
        case .mic: return Date().timeIntervalSince(lastMicSound)
        }
    }

    func run() async throws {
        writer.event(["type": "stage", "name": "content"])
        let content = try await shareableContent()
        writer.event(["type": "stage", "name": "config"])
        guard !content.displays.isEmpty else { throw NSError(domain: "Snag", code: 2,
            userInfo: [NSLocalizedDescriptionKey: "no displays available"]) }
        let index = min(max(options.display, 0), content.displays.count - 1)
        let display = content.displays[index]
        // A CGWindowID targets one app window; SCK does the compositing on the
        // GPU, so this costs no CPU readback. 0 means capture the whole display.
        var filter: SCContentFilter
        if options.windowID != 0 {
            // A missing window (minimised, moved to another Space or recreated)
            // must not silently become a full-display capture containing other
            // apps. Fail so the Go side can report the real reason and retry.
            guard let window = content.windows.first(where: { $0.windowID == options.windowID }) else {
                throw NSError(domain: "Snag", code: 6,
                              userInfo: [NSLocalizedDescriptionKey: "capture window is no longer available"])
            }
            // SCContentFilter(desktopIndependentWindow:) trips CoreGraphics'
            // lazy CGS_REQUIRE_INIT assertion unless CoreGraphics is touched
            // first. Querying the display list performs that initialisation.
            var displayCount: UInt32 = 0
            _ = CGGetOnlineDisplayList(0, nil, &displayCount)
            filter = await MainActor.run { SCContentFilter(desktopIndependentWindow: window) }
        } else {
            filter = SCContentFilter(display: display, excludingWindows: [])
        }

        let config = SCStreamConfiguration()
        config.width = options.width
        config.height = options.height
        config.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange
        config.minimumFrameInterval = CMTime(value: 1, timescale: Int32(options.fps))
        config.showsCursor = options.cursor
        config.queueDepth = 5
        config.capturesAudio = options.systemAudio
        config.excludesCurrentProcessAudio = true
        config.sampleRate = 48000
        config.channelCount = 2

        writer.event(["type": "stage", "name": "encoder"])
        guard let enc = VTEncoder(writer: writer, width: options.width, height: options.height,
                                  fps: options.fps, bitrateKbps: options.kbps,
                                  hevc: options.hevc, profile: options.profile,
                                  queue: videoQueue) else {
            throw NSError(domain: "Snag", code: 3,
                          userInfo: [NSLocalizedDescriptionKey: "no hardware VideoToolbox encoder"])
        }
        encoder = enc
        if options.systemAudio {
            gameAudio = AACEncoder(rate: 48000, channels: 2,
                                   bitrate: UInt32(max(options.kbps / 8, 96_000)))
        }
        if options.mic {
            micAudio = AACEncoder(rate: 48000, channels: 1, bitrate: 64000)
            startMic()
        }
        startSilencePadding()

        let stream = SCStream(filter: filter, configuration: config, delegate: self)
        try stream.addStreamOutput(self, type: .screen, sampleHandlerQueue: videoQueue)
        if options.systemAudio {
            try stream.addStreamOutput(self, type: .audio, sampleHandlerQueue: audioQueue)
        }
        // App Nap would throttle the capture/encode queues when the app is
        // hidden behind a fullscreen game. Hold a latency-critical activity
        // for exactly the lifetime of the stream, then release it in stop().
        activity = ProcessInfo.processInfo.beginActivity(
            options: [.userInitiated, .latencyCritical],
            reason: "Snag screen capture and encoding")
        writer.event(["type": "appNap", "disabled": true])
        writer.event(["type": "stage", "name": "startCapture"])
        try await stream.startCapture()
        self.stream = stream
        writer.event(["type": "ready", "width": options.width, "height": options.height,
                      "fps": options.fps, "display": index, "windowID": Int(options.windowID),
                      "profile": options.profile,
                      "systemAudio": options.systemAudio, "mic": options.mic])
    }

    func stop() {
        if let token = activity {
            ProcessInfo.processInfo.endActivity(token)
            activity = nil
            writer.event(["type": "appNap", "disabled": false])
        }
        stream?.stopCapture { error in
            if let error = error {
                self.writer.event(["type": "error", "message": "stream stop failed: \(error.localizedDescription)"])
            }
        }
        stream = nil
        micEngine?.stop()
        micEngine?.inputNode.removeTap(onBus: 0)
        micEngine = nil
        encoder = nil
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        writer.event(["type": "error", "message": "stream stopped: \(error.localizedDescription)"])
        // An unexpected stop leaves no frames coming; exiting lets Go's restart
        // path recover immediately instead of waiting for the 8 s stall watchdog.
        exit(5)
    }

    func stream(_ stream: SCStream, didOutputSampleBuffer buffer: CMSampleBuffer,
                of outputType: SCStreamOutputType) {
        switch outputType {
        case .screen:
            guard let pixel = CMSampleBufferGetImageBuffer(buffer) else { return }
            encoder?.encode(pixel, pts: CMSampleBufferGetPresentationTimeStamp(buffer))
        case .audio:
            guard let floats = floats(from: buffer) else { return }
            markSound(.game)
            let pts = writer.ticks()
            let data = gameAudio?.encode(floats, pts: pts) ?? Data()
            if !data.isEmpty { writer.audio(data, pts: pts, mic: false) }
        default:
            break
        }
    }

    /// SCK delivers non-interleaved (planar) float32: one AudioBuffer per
    /// channel. Reading the raw block as interleaved pairs consecutive left
    /// samples and plays the track at double speed. Always go through the
    /// AudioBufferList and interleave explicitly.
    private func floats(from buffer: CMSampleBuffer) -> [Float]? {
        var size = 0
        var block: CMBlockBuffer?
        let flags = CMSampleBufferGetAudioBufferListWithRetainedBlockBuffer(
            buffer, bufferListSizeNeededOut: &size, bufferListOut: nil,
            bufferListSize: 0, blockBufferAllocator: nil,
            blockBufferMemoryAllocator: nil, flags: 0, blockBufferOut: nil)
        guard flags == noErr, size > 0 else { return nil }
        let raw = UnsafeMutableRawPointer.allocate(byteCount: size, alignment: 16)
        defer { raw.deallocate() }
        let list = raw.assumingMemoryBound(to: AudioBufferList.self)
        guard CMSampleBufferGetAudioBufferListWithRetainedBlockBuffer(
            buffer, bufferListSizeNeededOut: nil, bufferListOut: list,
            bufferListSize: size, blockBufferAllocator: nil,
            blockBufferMemoryAllocator: nil, flags: 0, blockBufferOut: &block) == noErr else {
            return nil
        }
        let nbuf = Int(list.pointee.mNumberBuffers)
        guard nbuf > 0 else { return nil }
        let frames = Int(CMSampleBufferGetNumSamples(buffer))
        let buffers = UnsafeBufferPointer<AudioBuffer>(
            start: UnsafeRawPointer(list).advanced(by: MemoryLayout<AudioBufferList>.size)
                .assumingMemoryBound(to: AudioBuffer.self), count: nbuf)
        // Already interleaved (one buffer carrying both channels).
        if nbuf == 1, buffers[0].mNumberChannels > 1,
           let data = buffers[0].mData {
            let n = min(frames * Int(buffers[0].mNumberChannels),
                        Int(buffers[0].mDataByteSize) / MemoryLayout<Float>.size)
            return Array(UnsafeRawPointer(data).withMemoryRebound(to: Float.self, capacity: n) {
                UnsafeBufferPointer(start: $0, count: n)
            })
        }
        // Planar: interleave plane i into output sample i.
        var out = [Float](repeating: 0, count: frames * nbuf)
        for (ch, b) in buffers.enumerated() {
            guard let data = b.mData else { continue }
            let available = Int(b.mDataByteSize) / MemoryLayout<Float>.size
            let ptr = data.assumingMemoryBound(to: Float.self)
            for i in 0..<min(frames, available) {
                out[i * nbuf + ch] = ptr[i]
            }
        }
        return out
    }

    private func startMic() {
        let engine = AVAudioEngine()
        let input = engine.inputNode
        let format = input.outputFormat(forBus: 0)
        let target = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: 48000,
                                   channels: 1, interleaved: false)!
        let converter = AVAudioConverter(from: format, to: target)
        input.installTap(onBus: 0, bufferSize: 1024, format: format) { [weak self] pcm, _ in
            guard let self = self else { return }
            // Never feed native-rate/interleaved samples to the 48 kHz mono AAC
            // encoder: that produces a clip whose mic track is detuned. If the
            // cached converter was not usable, build one from the actual tap
            // format, and drop the frame with an error if conversion fails.
            var floats: [Float]?
            if let conv = converter ?? AVAudioConverter(from: pcm.format, to: target),
               let outBuffer = AVAudioPCMBuffer(pcmFormat: target, frameCapacity: 1024),
               conv.convert(to: outBuffer, error: nil,
                    withInputFrom: { _, status in
                        status.pointee = .haveData
                        return pcm
                    }) == .haveData,
               let channel = outBuffer.floatChannelData?[0] {
                floats = Array(UnsafeBufferPointer(start: channel, count: Int(outBuffer.frameLength)))
            } else {
                self.writer.event(["type": "error", "message": "mic conversion failed at \(pcm.format.sampleRate) Hz"])
            }
            guard let floats = floats else { return }
            let pts = self.writer.ticks()
            let data = self.micAudio?.encode(floats, pts: pts) ?? Data()
            if !data.isEmpty { self.writer.audio(data, pts: pts, mic: true) }
            self.markSound(.mic)
        }
        do { try engine.start(); micEngine = engine }
        catch { writer.event(["type": "error", "message": "mic failed: \(error.localizedDescription)"]) }
    }

    /// Keep audio on the same clock as video when a source goes quiet, so a
    /// saved clip never drifts out of sync.
    private func startSilencePadding() {
        silenceQueue.asyncAfter(deadline: .now() + .seconds(1)) { [weak self] in
            guard let self = self else { return }
            let pts = self.writer.ticks()
            if self.options.systemAudio, self.soundAge(.game) > 0.25,
               let data = self.gameAudio?.encode([Float](repeating: 0, count: 1024 * 2), pts: pts),
               !data.isEmpty {
                self.writer.audio(data, pts: pts, mic: false)
            }
            if self.options.mic, self.soundAge(.mic) > 0.25,
               let data = self.micAudio?.encode([Float](repeating: 0, count: 1024), pts: pts),
               !data.isEmpty {
                self.writer.audio(data, pts: pts, mic: true)
            }
            self.startSilencePadding()
        }
    }
}

// MARK: - Synthetic self test (no TCC permission required)

@available(macOS 13.0, *)
func selfTest(writer: FrameWriter) throws {
    let w = 320, h = 180
    let queue = DispatchQueue(label: "gg.snag.selftest")
    guard let encoder = VTEncoder(writer: writer, width: w, height: h, fps: 30,
                                  bitrateKbps: 1500, hevc: false, queue: queue) else {
        throw NSError(domain: "Snag", code: 4, userInfo: [NSLocalizedDescriptionKey: "no VT encoder"])
    }
    var pixel: CVPixelBuffer?
    CVPixelBufferCreate(nil, w, h, kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange, nil, &pixel)
    guard let buffer = pixel else { throw NSError(domain: "Snag", code: 5) }
    CVPixelBufferLockBaseAddress(buffer, [])
    if let base = CVPixelBufferGetBaseAddressOfPlane(buffer, 0) {
        memset(base, 128, CVPixelBufferGetBytesPerRowOfPlane(buffer, 0) * h)
    }
    CVPixelBufferUnlockBaseAddress(buffer, [])
    for i in 0..<60 {
        let pts = CMTime(value: Int64(i), timescale: 30)
        encoder.encode(buffer, pts: pts)
        Thread.sleep(forTimeInterval: 1.0 / 30.0)
    }
    Thread.sleep(forTimeInterval: 0.5)
    writer.event(["type": "done", "frames": 60, "hardware": encoder.hardware])
}

// MARK: - Keychain (secret passed on stdin, never in argv)

private func keychainQuery() -> [String: Any] {
    [kSecClass as String: kSecClassGenericPassword,
     kSecAttrService as String: "gg.snag.desktop",
     kSecAttrAccount as String: "ai-key"]
}

private func keychainSet(_ secret: Data) -> Bool {
    let query = keychainQuery()
    var status = SecItemUpdate(query as CFDictionary, [kSecValueData as String: secret] as CFDictionary)
    if status == errSecItemNotFound {
        var add = query
        add[kSecValueData as String] = secret
        status = SecItemAdd(add as CFDictionary, nil)
    }
    return status == errSecSuccess
}

private func keychainGet() -> String? {
    var query = keychainQuery()
    query[kSecReturnData as String] = true
    query[kSecMatchLimit as String] = kSecMatchLimitOne
    var item: CFTypeRef?
    guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess,
          let data = item as? Data else { return nil }
    return String(data: data, encoding: .utf8)
}

// MARK: - Utility commands

func permissionsJSON() -> [String: Any] {
    let screen = CGPreflightScreenCaptureAccess()
    let mic = AVCaptureDevice.authorizationStatus(for: .audio)
    let micName = ["notDetermined", "restricted", "denied", "authorized"]
    return ["screen": screen,
            "mic": micName[min(max(mic.rawValue, 0), 3)],
            "micRaw": mic.rawValue]
}

func probeJSON() -> [String: Any] {
    var encoders: [[String: Any]] = []
    for (name, hevc, profile) in [
        ("h264_videotoolbox", false, ""),
        ("hevc_videotoolbox", true, ""),
        ("hevc10_videotoolbox", true, "main10"),
    ] {
        let spec: [CFString: Any] = [
            kVTVideoEncoderSpecification_EnableHardwareAcceleratedVideoEncoder: true,
            kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder: true,
        ]
        var session: VTCompressionSession?
        let st = VTCompressionSessionCreate(allocator: nil, width: 1280, height: 720,
            codecType: hevc ? kCMVideoCodecType_HEVC : kCMVideoCodecType_H264,
            encoderSpecification: spec as CFDictionary, imageBufferAttributes: nil,
            compressedDataAllocator: nil, outputCallback: nil, refcon: nil,
            compressionSessionOut: &session)
        var id = "unavailable"
        var hardware = false
        if st == noErr, let s = session {
            if profile == "main10" {
                VTSessionSetProperty(s, key: kVTCompressionPropertyKey_ProfileLevel,
                                     value: kVTProfileLevel_HEVC_Main10_AutoLevel)
            }
            var out: Unmanaged<CFString>?
            if VTSessionCopyProperty(s, key: kVTCompressionPropertyKey_EncoderID,
                                     allocator: nil, valueOut: &out) == noErr {
                id = (out?.takeRetainedValue() as String?) ?? id
            }
            var hw: Unmanaged<CFBoolean>?
            if VTSessionCopyProperty(s, key: kVTCompressionPropertyKey_UsingHardwareAcceleratedVideoEncoder,
                                     allocator: nil, valueOut: &hw) == noErr,
               let h = hw {
                hardware = CFBooleanGetValue(h.takeRetainedValue())
            }
            VTCompressionSessionInvalidate(s)
        }
        encoders.append(["name": name, "available": st == noErr,
                         "hardware": hardware, "encoderID": id, "profile": profile])
    }
    return ["encoders": encoders, "permissions": permissionsJSON()]
}

/// Save feedback near the corner of the screen. It is a non-activating panel
/// with sharingType = .none, so it neither steals focus from the game nor
/// appears inside a ScreenCaptureKit clip.
func showPopup(title: String, sub: String, progress: Double?, seconds: Double) {
    let app = NSApplication.shared
    app.setActivationPolicy(.accessory)
    let width: CGFloat = 320
    let panel = NSPanel(contentRect: NSRect(x: 0, y: 0, width: width, height: 84),
                        styleMask: [.borderless, .nonactivatingPanel],
                        backing: .buffered, defer: false)
    panel.level = .floating
    panel.isOpaque = false
    panel.backgroundColor = NSColor.clear
    panel.sharingType = .none
    panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
    panel.hasShadow = true

    let root = NSView(frame: NSRect(x: 0, y: 0, width: width, height: 84))
    root.wantsLayer = true
    root.layer?.cornerRadius = 12
    root.layer?.backgroundColor = NSColor(calibratedWhite: 0.08, alpha: 0.92).cgColor
    panel.contentView = root

    let titleField = NSTextField(labelWithString: title)
    titleField.frame = NSRect(x: 16, y: 46, width: width - 32, height: 22)
    titleField.font = NSFont.systemFont(ofSize: 14, weight: .semibold)
    titleField.textColor = .white
    titleField.drawsBackground = false
    root.addSubview(titleField)

    let subField = NSTextField(labelWithString: sub)
    subField.frame = NSRect(x: 16, y: 20, width: width - 32, height: 20)
    subField.font = NSFont.systemFont(ofSize: 11)
    subField.textColor = NSColor(calibratedWhite: 0.75, alpha: 1)
    subField.drawsBackground = false
    root.addSubview(subField)

    if let progress = progress {
        let bar = NSProgressIndicator(frame: NSRect(x: 16, y: 10, width: width - 32, height: 4))
        bar.style = .bar
        bar.isIndeterminate = false
        bar.doubleValue = progress * 100
        root.addSubview(bar)
    }

    let screen = NSScreen.main?.frame ?? NSRect(x: 0, y: 0, width: 1920, height: 1080)
    panel.setFrameOrigin(NSPoint(x: screen.maxX - width - 24, y: screen.maxY - 108))
    panel.orderFrontRegardless()
    RunLoop.main.run(until: Date().addingTimeInterval(seconds))
}

@available(macOS 13.0, *)
func windowsJSON() async -> [[String: Any]] {
    do {
        let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
        return content.windows.compactMap { w in
            guard w.windowID != 0 else { return nil }
            return ["windowID": Int(w.windowID),
                    "title": w.title ?? "",
                    "owner": w.owningApplication?.applicationName ?? "",
                    "width": Int(w.frame.width), "height": Int(w.frame.height)]
        }
    } catch {
        return []
    }
}

func displaysJSON() -> [[String: Any]] {
    var count: UInt32 = 0
    guard CGGetOnlineDisplayList(0, nil, &count) == CGError.success else { return [] }
    var ids = [CGDirectDisplayID](repeating: 0, count: Int(count))
    guard CGGetOnlineDisplayList(count, &ids, &count) == CGError.success else { return [] }
    return ids.enumerated().map { index, id in
        let bounds = CGDisplayBounds(id)
        return ["index": index, "left": Int(bounds.origin.x), "top": Int(bounds.origin.y),
                "width": Int(bounds.width), "height": Int(bounds.height),
                "primary": CGDisplayIsMain(id) != 0, "label": "Display \(index + 1)"]
    }
}

func frontmostJSON() -> [String: Any] {
    let app = NSWorkspace.shared.frontmostApplication
    return ["name": app?.localizedName ?? "", "bundle": app?.bundleIdentifier ?? "",
            "exe": app?.executableURL?.lastPathComponent ?? ""]
}

func parseArgs(_ args: [String]) -> [String: String] {
    var out: [String: String] = [:]
    var i = 0
    while i < args.count {
        if args[i].hasPrefix("--"), i + 1 < args.count {
            out[String(args[i].dropFirst(2))] = args[i + 1]
            i += 2
        } else { i += 1 }
    }
    return out
}

func intArg(_ args: [String: String], _ key: String, _ fallback: Int) -> Int {
    Int(args[key] ?? "") ?? fallback
}

func main() async {
    let argv = Array(CommandLine.arguments.dropFirst())
    guard let command = argv.first else {
        fputs("usage: SnagCapture <capture|probe|permissions|request-screen|request-mic|trash|copyfiles|copytext|selftest>\n", stderr)
        exit(2)
    }
    let args = Array(argv.dropFirst())
    let parsed = parseArgs(args)

    switch command {
    case "probe":
        let data = try! JSONSerialization.data(withJSONObject: probeJSON(), options: [.sortedKeys])
        FileHandle.standardOutput.write(data)
        FileHandle.standardOutput.write(Data("\n".utf8))
    case "permissions":
        let data = try! JSONSerialization.data(withJSONObject: permissionsJSON(), options: [.sortedKeys])
        FileHandle.standardOutput.write(data)
        FileHandle.standardOutput.write(Data("\n".utf8))
    case "popup":
        let title = parsed["title"] ?? ""
        let sub = parsed["sub"] ?? ""
        let seconds = Double(parsed["seconds"] ?? "2.6") ?? 2.6
        var pct: Double? = nil
        if let raw = parsed["progress"], let p = Double(raw) { pct = p }
        if #available(macOS 10.15, *) {
            let chosen = pct
            await MainActor.run { showPopup(title: title, sub: sub, progress: chosen, seconds: seconds) }
        }
    case "windows":
        if #available(macOS 13.0, *) {
            let list = await windowsJSON()
            let data = try! JSONSerialization.data(withJSONObject: list, options: [.sortedKeys])
            FileHandle.standardOutput.write(data)
            FileHandle.standardOutput.write(Data("\n".utf8))
        } else {
            FileHandle.standardOutput.write(Data("[]\n".utf8))
        }
    case "displays":
        let data = try! JSONSerialization.data(withJSONObject: displaysJSON(), options: [.sortedKeys])
        FileHandle.standardOutput.write(data)
        FileHandle.standardOutput.write(Data("\n".utf8))
    case "frontmost":
        let data = try! JSONSerialization.data(withJSONObject: frontmostJSON(), options: [.sortedKeys])
        FileHandle.standardOutput.write(data)
        FileHandle.standardOutput.write(Data("\n".utf8))
    case "setkey":
        let secret = FileHandle.standardInput.readDataToEndOfFile()
        if !keychainSet(secret) { fputs("keychain write failed\n", stderr); exit(4) }
    case "getkey":
        if let secret = keychainGet() { FileHandle.standardOutput.write(Data(secret.utf8)) }
    case "request-screen":
        CGRequestScreenCaptureAccess()
    case "request-mic":
        if #available(macOS 10.15, *) {
            AVCaptureDevice.requestAccess(for: .audio) { _ in exit(0) }
            try? await Task.sleep(nanoseconds: 10_000_000_000)
        }
    case "trash":
        for path in args {
            let url = URL(fileURLWithPath: path)
            do {
                try FileManager.default.trashItem(at: url, resultingItemURL: nil)
            } catch {
                // Never hide a permanent delete behind a success result: report
                // it to Go so the UI can tell the user what actually happened.
                do {
                    try FileManager.default.removeItem(at: url)
                    fputs("permanently deleted \(path): Trash is unavailable\n", stderr)
                    exit(6)
                } catch {
                    fputs("could not move \(path) to Trash: \(error)\n", stderr)
                    exit(7)
                }
            }
        }
    case "copyfiles":
        let urls = args.map { URL(fileURLWithPath: $0) }
        let pb = NSPasteboard.general
        pb.clearContents()
        pb.writeObjects(urls as [NSPasteboardWriting])
    case "copytext":
        let text = args.joined(separator: " ")
        let pb = NSPasteboard.general
        pb.clearContents()
        pb.setString(text, forType: .string)
    case "selftest":
        if #available(macOS 13.0, *) {
            let writer = FrameWriter()
            writer.start()
            do { try selfTest(writer: writer) }
            catch { writer.event(["type": "error", "message": "\(error)"]) }
        } else {
            fputs("macOS 13 required\n", stderr)
            exit(3)
        }
    case "capture":
        if #available(macOS 13.0, *) {
            let writer = FrameWriter()
            writer.start()
            var opts = Capture.Options(
                width: intArg(parsed, "width", 1920),
                height: intArg(parsed, "height", 1080),
                fps: intArg(parsed, "fps", 60),
                kbps: intArg(parsed, "kbps", 10000),
                hevc: parsed["codec"] == "hevc" || parsed["codec"] == "hevc10",
                cursor: parsed["cursor"] != "0",
                display: intArg(parsed, "display", 0),
                windowID: UInt32(intArg(parsed, "window", 0)),
                profile: parsed["codec"] == "hevc10" ? "main10" : "",
                systemAudio: parsed["system-audio"] != "0",
                mic: parsed["mic"] == "1")
            if let w = parsed["outWidth"], let h = parsed["outHeight"],
               let ow = Int(w), let oh = Int(h) {
                opts.width = ow
                opts.height = oh
            }
            let capture = Capture(writer: writer, options: opts)
            writer.event(["type": "starting"])
            // SCK and its XPC delegates need a running main run loop; blocking
            // the main thread here would stall startCapture forever.
            Task {
                do { try await capture.run() }
                catch { writer.event(["type": "error", "message": "\(error)"]) }
            }
            // Go owns the process lifetime and kills it on context cancel.
            // Do not watch stdin: a detached launch has stdin at EOF and would
            // shut the stream down before it ever starts.
            // An unchecked continuation is intentional: the process is killed
            // by Go, so this await never resumes. A checked continuation printed
            // a Swift runtime warning on every capture.
            await withUnsafeContinuation { (_: UnsafeContinuation<Void, Never>) in
                DispatchQueue.main.async { RunLoop.main.run() }
            }
        } else {
            fputs("macOS 13 required\n", stderr)
            exit(3)
        }
    default:
        fputs("unknown command \(command)\n", stderr)
        exit(2)
    }
}

await main()
