// One recording being made with this device's microphone. The microphone is asked
// for only when the parent starts, is let go the moment the recording stops, and nothing
// leaves this device until the parent adds the recording to a card.
import { recordFailure, type RecordType } from "./recording";

/** A microphone that is recording: what the browser's own recorder gives, as far as it is
 *  used here, so a test can stand in for it. */
export interface Taking {
  ondata: ((part: Blob) => void) | null;
  onstop: (() => void) | null;
  onerror: (() => void) | null;
  start(): void;
  pause(): void;
  resume(): void;
  stop(): void;
  /** Lets the microphone go. */
  close(): void;
}

/** What recording needs of the device. */
export interface RecordDevice {
  /** Asks for the microphone and makes ready to record in a type. */
  open(type: string): Promise<Taking>;
  /** Keeps the screen on while recording; the answer lets it sleep again. */
  awake(): Promise<() => void>;
  now(): number; // ms
}

/** Whether this browser can record at all, and tell which types it records. */
export function canRecord(): boolean {
  return (
    typeof MediaRecorder !== "undefined" &&
    typeof navigator !== "undefined" &&
    typeof navigator.mediaDevices?.getUserMedia === "function"
  );
}

/** Whether this browser records a type. */
export function browserRecords(type: string): boolean {
  return canRecord() && MediaRecorder.isTypeSupported(type);
}

/** The browser's own microphone and recorder. */
export function browserDevice(): RecordDevice {
  return {
    async open(type) {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      let recorder: MediaRecorder;
      try {
        recorder = new MediaRecorder(stream, { mimeType: type });
      } catch (e) {
        for (const track of stream.getTracks()) track.stop();
        throw e;
      }
      const taking: Taking = {
        ondata: null,
        onstop: null,
        onerror: null,
        start: () => recorder.start(1000),
        pause: () => recorder.pause(),
        resume: () => recorder.resume(),
        stop: () => recorder.stop(),
        close: () => {
          for (const track of stream.getTracks()) track.stop();
        },
      };
      recorder.ondataavailable = (event) => taking.ondata?.(event.data);
      recorder.onstop = () => taking.onstop?.();
      recorder.onerror = () => taking.onerror?.();
      return taking;
    },
    async awake() {
      try {
        const lock = await navigator.wakeLock?.request("screen");
        return () => void lock?.release().catch(() => undefined);
      } catch {
        return () => undefined; // the screen may sleep; the recording still runs while the page shows
      }
    },
    now: () => performance.now(),
  };
}

export type RecordState =
  | "idle" // nothing recorded
  | "asking" // waiting for the parent to allow the microphone
  | "recording"
  | "paused"
  | "ending" // stopped, and the last of it is being gathered
  | "done" // a recording to hear, add or discard
  | "failed";

const TICK = 200; // ms between looks at the clock

export class Recorder {
  state = $state<RecordState>("idle");
  seconds = $state(0);
  error = $state("");
  blob = $state<Blob | null>(null);
  /** It stopped by itself, at the longest a recording runs. */
  capped = $state(false);

  #device: RecordDevice;
  #type: RecordType;
  #limit: number;
  #taking: Taking | null = null;
  #parts: Blob[] = [];
  #before = 0; // ms recorded before the stretch now running
  #since = 0;
  #timer: ReturnType<typeof setInterval> | undefined;
  #sleep: (() => void) | null = null;
  #closed = false;

  /** limit is the most seconds one recording runs. */
  constructor(device: RecordDevice, type: RecordType, limit: number) {
    this.#device = device;
    this.#type = type;
    this.#limit = limit;
  }

  /** Asks for the microphone and starts recording. */
  async start(): Promise<void> {
    if (this.state !== "idle" && this.state !== "failed") return;
    this.state = "asking";
    this.error = "";
    let taking: Taking;
    try {
      taking = await this.#device.open(this.#type.type);
    } catch (e) {
      if (!this.#closed) this.#fail(recordFailure(e));
      return;
    }
    if (this.#closed) return taking.close();
    this.#taking = taking;
    this.#parts = [];
    this.#before = 0;
    this.seconds = 0;
    this.capped = false;
    taking.ondata = (part) => {
      if (part.size > 0) this.#parts.push(part);
    };
    taking.onstop = () => this.#finish();
    taking.onerror = () => this.#fail("record_failed");
    taking.start();
    this.#since = this.#device.now();
    this.state = "recording";
    this.#timer = setInterval(() => this.#look(), TICK);
    void this.#device.awake().then((sleep) => {
      if (this.state === "recording" || this.state === "paused") this.#sleep = sleep;
      else sleep();
    });
  }

  #elapsed(): number {
    return this.#before + (this.state === "recording" ? this.#device.now() - this.#since : 0);
  }

  // look moves the clock on, and stops a recording that has run as long as one may.
  #look(): void {
    const ms = this.#elapsed();
    this.seconds = Math.min(this.#limit, ms / 1000);
    if (this.state === "recording" && ms >= this.#limit * 1000) {
      this.capped = true;
      this.stop();
    }
  }

  pause(): void {
    if (this.state !== "recording") return;
    this.#before = this.#elapsed();
    this.state = "paused";
    this.#taking?.pause();
    this.#look();
  }

  resume(): void {
    if (this.state !== "paused") return;
    this.#since = this.#device.now();
    this.state = "recording";
    this.#taking?.resume();
  }

  /** Stops recording; what was recorded is there to hear once it is gathered. */
  stop(): void {
    if (this.state !== "recording" && this.state !== "paused") return;
    this.#before = Math.min(this.#elapsed(), this.#limit * 1000);
    this.state = "ending";
    this.seconds = this.#before / 1000;
    this.#taking?.stop();
  }

  #release(): void {
    clearInterval(this.#timer);
    this.#timer = undefined;
    this.#taking?.close();
    this.#taking = null;
    this.#sleep?.();
    this.#sleep = null;
  }

  #finish(): void {
    if (this.state !== "ending") return;
    this.#release();
    const blob = new Blob(this.#parts, { type: this.#type.kept });
    this.#parts = [];
    if (blob.size === 0) return this.#fail("record_empty");
    this.blob = blob;
    this.state = "done";
  }

  #fail(code: string): void {
    this.#release();
    this.#parts = [];
    this.blob = null;
    this.error = code;
    this.state = "failed";
  }

  /** Throws the recording away, ready to record again. */
  discard(): void {
    if (this.state !== "done" && this.state !== "failed") return;
    this.blob = null;
    this.seconds = 0;
    this.capped = false;
    this.error = "";
    this.state = "idle";
  }

  /** The sheet is gone: the microphone is let go and nothing is kept. */
  close(): void {
    this.#closed = true;
    this.#release();
    this.#parts = [];
    this.blob = null;
    this.state = "idle";
  }
}

/** The address this page was loaded from, which is not where the app has moved to since. */
export function loadedAddress(): string {
  const entry = performance.getEntriesByType("navigation")[0];
  return entry?.name || location.href;
}
