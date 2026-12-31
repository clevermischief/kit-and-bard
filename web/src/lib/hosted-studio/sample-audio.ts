// Synthesizes a short, original, license-free (CC0) music-box chime WAV in the browser
// so Hosted Studio visitors can test MYO drafts & Listen without local MP3 files.

const SAMPLE_RATE = 22050;
const NOTES_HZ = [523.25, 659.25, 783.99, 1046.5, 783.99, 659.25, 587.33, 523.25];
const NOTE_SECONDS = 0.45;

function writeASCII(view: DataView, offset: number, text: string): void {
  for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i));
}

export function createSampleStoryClipWAV(): { bytes: Uint8Array; duration: number; name: string } {
  const totalSeconds = NOTES_HZ.length * NOTE_SECONDS;
  const totalSamples = Math.floor(totalSeconds * SAMPLE_RATE);
  const dataBytes = totalSamples * 2;
  const buffer = new ArrayBuffer(44 + dataBytes);
  const view = new DataView(buffer);

  writeASCII(view, 0, "RIFF");
  view.setUint32(4, 36 + dataBytes, true);
  writeASCII(view, 8, "WAVE");
  writeASCII(view, 12, "fmt ");
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true); // PCM
  view.setUint16(22, 1, true); // mono
  view.setUint32(24, SAMPLE_RATE, true);
  view.setUint32(28, SAMPLE_RATE * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  writeASCII(view, 36, "data");
  view.setUint32(40, dataBytes, true);

  const noteSamples = Math.floor(NOTE_SECONDS * SAMPLE_RATE);
  for (let i = 0; i < totalSamples; i++) {
    const noteIdx = Math.min(NOTES_HZ.length - 1, Math.floor(i / noteSamples));
    const tNote = (i - noteIdx * noteSamples) / SAMPLE_RATE;
    const freq = NOTES_HZ[noteIdx] ?? 523.25;
    const attack = Math.min(1, tNote / 0.015);
    const decay = Math.exp(-tNote * 4.5);
    const wave =
      Math.sin(2 * Math.PI * freq * tNote) * 0.7 + Math.sin(2 * Math.PI * freq * 2 * tNote) * 0.2;
    const sample = Math.max(-1, Math.min(1, wave * attack * decay * 0.45));
    view.setInt16(44 + i * 2, Math.round(sample * 32767), true);
  }

  return {
    bytes: new Uint8Array(buffer),
    duration: Math.ceil(totalSeconds),
    name: "01 - Woodland Chimes (Sample).wav",
  };
}
