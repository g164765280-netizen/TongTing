import AVFoundation
import CoreAudio

@main struct Tests {
  static func main() throws {
    let fmt = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 2)!
    let interleaved = AVAudioFormat(
      commonFormat: .pcmFormatFloat32, sampleRate: 48000, channels: 2, interleaved: true)!
    let checks: [(Mix, Float, Float)] = [
      (.stereo, 0.25, -0.125), (.mono, 0.0625, 0.0625), (.left, 0.25, 0.25),
      (.right, -0.125, -0.125), (.swap, -0.125, 0.25),
    ]
    for inputFormat in [fmt, interleaved] {
      let input = AVAudioPCMBuffer(pcmFormat: inputFormat, frameCapacity: 2048)!
      input.frameLength = 2048
      let data = input.floatChannelData!
      for i in 0..<2048 {
        if inputFormat.isInterleaved {
          data[0][2 * i] = 0.5
          data[0][2 * i + 1] = -0.25
        } else {
          data[0][i] = 0.5
          data[1][i] = -0.25
        }
      }
      let output = AVAudioPCMBuffer(pcmFormat: fmt, frameCapacity: 2048)!
      output.frameLength = 2048
      let dest = output.floatChannelData!
      let pipes = checks.map { Pipe(rate: 48000, plan: Plan(output: "", mix: $0.0, gain: 0.5)) }
      for pipe in pipes { pipe.push(input.audioBufferList) }
      for (pipe, check) in zip(pipes, checks) {
        pipe.pull(output.mutableAudioBufferList, 2048)
        for i in 0..<2048 { precondition(dest[0][i] == check.1 && dest[1][i] == check.2) }
        pipe.pull(output.mutableAudioBufferList, 2048)
        for i in 0..<2048 { precondition(dest[0][i] == 0 && dest[1][i] == 0) }
      }
    }
    // Exercise two independent engine graphs offline with different sample rates.
    var engines = [AVAudioEngine]()
    let destFormat = AVAudioFormat(standardFormatWithSampleRate: 44100, channels: 2)!
    for value: Float in [0.2, -0.3] {
      let input = AVAudioPCMBuffer(pcmFormat: fmt, frameCapacity: 4096)!
      input.frameLength = 4096
      for i in 0..<4096 {
        input.floatChannelData![0][i] = value
        input.floatChannelData![1][i] = 0
      }
      let pipe = Pipe(rate: 48000, plan: Plan(mix: .swap, gain: 1))
      pipe.push(input.audioBufferList)
      let engine = AVAudioEngine()
      try engine.enableManualRenderingMode(.offline, format: destFormat, maximumFrameCount: 1024)
      let node = AVAudioSourceNode(format: fmt) { _, _, n, b in
        pipe.pull(b, Int(n))
        return noErr
      }
      engine.attach(node)
      engine.connect(node, to: engine.mainMixerNode, format: fmt)
      try engine.start()
      engines.append(engine)
    }
    for (i, engine) in engines.enumerated() {
      let output = AVAudioPCMBuffer(pcmFormat: destFormat, frameCapacity: 1024)!
      let status = try engine.renderOffline(1024, to: output)
      precondition(status == .success)
      let value: Float = i == 0 ? 0.2 : -0.3
      for j in 300..<1000 {
        precondition(abs(output.floatChannelData![0][j]) < 0.0001)
        precondition(abs(output.floatChannelData![1][j] - value) < 0.01)
      }
      engine.stop()
    }
    print("PASS: dual offline output graphs 48 -> 44.1 kHz")
    print("PASS: independent taps, planar/interleaved stereo, 5 mappings, gain, silence")
  }
}
