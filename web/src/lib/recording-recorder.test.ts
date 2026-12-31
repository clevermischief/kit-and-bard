import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RECORD_TYPES } from "./recording";
import { Recorder, type RecordDevice, type Taking } from "./recording.svelte";

// A microphone made up for the test: it notes what was asked of it, and gives the sound
// the test hands it when recording stops.
class FakeMicrophone implements Taking {
  ondata: ((part: Blob) => void) | null = null;
  onstop: (() => void) | null = null;
  onerror: (() => void) | null = null;
  asked: string[] = [];
  sound: string[] = ["abc", "defg"];
  start = () => void this.asked.push("start");
  pause = () => void this.asked.push("pause");
  resume = () => void this.asked.push("resume");
  close = () => void this.asked.push("close");
  stop = () => {
    this.asked.push("stop");
    for (const part of this.sound) this.ondata?.(new Blob([part]));
    this.onstop?.();
  };
}

function device(mic: FakeMicrophone, refuse?: Error) {
  const d = {
    clock: 0,
    asleep: 0, // times the screen was let sleep again
    types: [] as string[],
    open(type: string): Promise<Taking> {
      d.types.push(type);
      return refuse ? Promise.reject(refuse) : Promise.resolve(mic);
    },
    awake: () => Promise.resolve(() => void d.asleep++),
    now: () => d.clock,
  };
  return d satisfies RecordDevice;
}

const webm = RECORD_TYPES.find((t) => t.type === "audio/webm;codecs=opus");
if (!webm) throw new Error("no WebM type");
const settle = () => vi.advanceTimersByTimeAsync(0);

describe("one recording with this device's microphone", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  // Five seconds, a ten-second pause, three more seconds: eight seconds were recorded.
  it("counts only the time it was recording, and lets the microphone go when it stops", async () => {
    const mic = new FakeMicrophone(),
      d = device(mic),
      rec = new Recorder(d, webm, 3600);
    await rec.start();
    expect([rec.state, d.types]).toEqual(["recording", ["audio/webm;codecs=opus"]]);
    d.clock = 5000;
    rec.pause();
    expect([rec.state, rec.seconds]).toEqual(["paused", 5]);
    d.clock = 15000;
    rec.resume();
    d.clock = 18000;
    await vi.advanceTimersByTimeAsync(250);
    expect(rec.seconds).toBe(8);
    rec.stop();
    await settle();
    expect([rec.state, rec.seconds, rec.capped]).toEqual(["done", 8, false]);
    expect([rec.blob?.size, rec.blob?.type]).toEqual([7, "audio/webm"]);
    expect(mic.asked).toEqual(["start", "pause", "resume", "stop", "close"]);
    expect(d.asleep).toBe(1);
  });

  it("stops by itself at the longest a recording runs", async () => {
    const mic = new FakeMicrophone(),
      d = device(mic),
      rec = new Recorder(d, webm, 10);
    await rec.start();
    d.clock = 9900;
    await vi.advanceTimersByTimeAsync(200);
    expect([rec.state, rec.capped]).toEqual(["recording", false]);
    d.clock = 10300;
    await vi.advanceTimersByTimeAsync(200);
    expect([rec.state, rec.seconds, rec.capped]).toEqual(["done", 10, true]);
    expect(mic.asked).toEqual(["start", "stop", "close"]);
  });

  it("says why when the microphone is refused, and can be asked again", async () => {
    const refused = Object.assign(new Error("no"), { name: "NotAllowedError" });
    const rec = new Recorder(device(new FakeMicrophone(), refused), webm, 3600);
    await rec.start();
    expect([rec.state, rec.error, rec.blob]).toEqual(["failed", "record_denied", null]);
    await rec.start();
    expect(rec.state).toBe("failed");
  });

  it("fails a recording that holds no sound", async () => {
    const mic = new FakeMicrophone(),
      rec = new Recorder(device(mic), webm, 3600);
    mic.sound = [];
    await rec.start();
    rec.stop();
    expect([rec.state, rec.error, rec.blob]).toEqual(["failed", "record_empty", null]);
    expect(mic.asked).toEqual(["start", "stop", "close"]);
  });

  it("throws a recording away to record again", async () => {
    const mic = new FakeMicrophone(),
      d = device(mic),
      rec = new Recorder(d, webm, 3600);
    await rec.start();
    d.clock = 2000;
    rec.stop();
    expect(rec.state).toBe("done");
    rec.discard();
    expect([rec.state, rec.seconds, rec.blob]).toEqual(["idle", 0, null]);
    await rec.start();
    expect(rec.state).toBe("recording");
  });

  // The sheet can close while the browser is still asking. The microphone it then gives
  // is let go at once, and nothing records.
  it("lets the microphone go when the sheet closed before it was given", async () => {
    const mic = new FakeMicrophone(),
      rec = new Recorder(device(mic), webm, 3600);
    const starting = rec.start();
    rec.close();
    await starting;
    expect([rec.state, mic.asked]).toEqual(["idle", ["close"]]);
  });

  it("keeps nothing of a recording the sheet closed on", async () => {
    const mic = new FakeMicrophone(),
      d = device(mic),
      rec = new Recorder(d, webm, 3600);
    await rec.start();
    await settle();
    d.clock = 4000;
    rec.close();
    expect([rec.state, rec.blob, mic.asked, d.asleep]).toEqual([
      "idle",
      null,
      ["start", "close"],
      1,
    ]);
  });
});
