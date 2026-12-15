/**
 * A short two-note chime generated with WebAudio (no audio file to ship or
 * fetch): a soft falling fifth, loud enough to be noticed across a room,
 * short enough not to annoy.
 */
const NOTES: readonly { frequency: number; offset: number }[] = [
  { frequency: 987.77, offset: 0 }, // B5
  { frequency: 659.25, offset: 0.16 }, // E5
]
const PEAK_GAIN = 0.22
const NOTE_SECONDS = 0.7

/** Plays the chime on `ctx` (the context must be running). */
export function playChime(ctx: BaseAudioContext): void {
  const start = ctx.currentTime + 0.02
  for (const note of NOTES) {
    const at = start + note.offset
    const osc = ctx.createOscillator()
    osc.type = 'sine'
    osc.frequency.setValueAtTime(note.frequency, at)
    const gain = ctx.createGain()
    gain.gain.setValueAtTime(0.0001, at)
    gain.gain.exponentialRampToValueAtTime(PEAK_GAIN, at + 0.015)
    gain.gain.exponentialRampToValueAtTime(0.0001, at + NOTE_SECONDS)
    osc.connect(gain)
    gain.connect(ctx.destination)
    osc.start(at)
    osc.stop(at + NOTE_SECONDS + 0.05)
  }
}
