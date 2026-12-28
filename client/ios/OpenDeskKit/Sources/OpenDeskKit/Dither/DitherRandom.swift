struct DitherRandom {
  private var state: UInt32

  init(seed: String) {
    state = seed.unicodeScalars.reduce(0x811C_9DC5) { ($0 ^ $1.value) &* 0x0100_0193 }
  }

  mutating func next() -> Double {
    state &+= 0x9E37_79B9
    var mixed = (state ^ state >> 16) &* 0x21F0_AAAD
    mixed = (mixed ^ mixed >> 15) &* 0x735A_2D97
    return Double(mixed ^ mixed >> 15) / 4_294_967_296
  }

  mutating func between(_ low: Double, _ high: Double) -> Double {
    low + next() * (high - low)
  }

  mutating func pick(_ first: Double, _ second: Double) -> Double {
    next() < 0.5 ? first : second
  }
}
