import { describe, expect, it } from "vitest";
import {
  chapterText,
  displayedVolume,
  livePosition,
  playerLabel,
  playerState,
  sessionLost,
  sleepLeft,
  sleepMinutesSeconds,
} from "./player-presentation";
import { decodePlayers } from "./players";
import { samplePlayers } from "./player-fixtures";
import { controlEnabled } from "./player-controls";
import { decodeShellColour, shellPaint } from "./player-colours";

function player() {
  const base = samplePlayers()[0];
  if (!base) throw new Error("missing fixture");
  return {
    ...base,
    cover_url: "https://card-content.yotoplay.com/cover.jpg",
    icon_url: "https://media-secure-v2.api.yotoplay.com/icons/icon1234",
    slot_cover_url: "",
  };
}

describe("player presentation safety", () => {
  it("tells a lost dashboard session apart from a sleeping player", () => {
    const asleep = { ...player(), connection: "offline", mqtt_session: "connected" };
    const lost = { ...player(), connection: "offline", mqtt_session: "disconnected" };
    const starting = { ...player(), connection: "unknown", mqtt_session: "disconnected" };
    expect(sessionLost(asleep)).toBe(false);
    expect(sessionLost(lost)).toBe(true);
    expect(sessionLost(starting)).toBe(false);
    expect(playerState(lost)).not.toBe(playerState(asleep));
  });
  it("defaults every player to white independently of its name or identifier", () => {
    expect(decodeShellColour()).toBe("white");
    expect(decodeShellColour("")).toBe("white");
    for (const name of ["Orange", "Blue", "Purple"]) {
      const view = { ...player(), id: name, name, shell_colour: "" };
      const decoded = decodePlayers({ status: "ready", players: [view] }).players[0];
      expect(decoded?.shell_colour).toBe("white");
      expect(shellPaint(decoded?.shell_colour ?? "")).toBe("var(--shell-white)");
    }
  });
  it("displays zero through sixteen without enabling stale controls", () => {
    for (const [volume, step] of [
      [0, 0],
      [6, 1],
      [13, 2],
      [50, 8],
      [94, 15],
      [100, 16],
    ] as const) {
      const view = { ...player(), volume };
      expect(displayedVolume(view)).toBe(step);
      expect(controlEnabled(view, "volume_up")).toBe(false);
    }
    expect(displayedVolume({ ...player(), volume: null })).toBeNull();
  });

  it("rejects injected artwork, malformed ordinals and offline slot claims", () => {
    const changes = [
      { shell_colour: "bad" },
      { shell_colour: "#ffffff" },
      { cover_url: "https://evil.test/cover" },
      { cover_url: "https://user:secret@card-content.yotoplay.com/cover" },
      { slot_cover_url: "https://card-content.yotoplay.com/cover?token=secret" },
      { icon_url: "javascript:alert(1)" },
      { icon_url: "https://evil.test/icon" },
      { chapter_number: -1 },
      { chapter_number: 1.5 },
      { chapter_number: 1001 },
      { chapter_title: "x".repeat(513) },
      { position: -1 },
      { duration: Infinity },
      { connection: "offline", card_inserted: true },
      { card_inserted: "yes" },
    ];
    for (const change of changes) {
      expect(() =>
        decodePlayers({ status: "ready", players: [{ ...player(), ...change }] }),
      ).toThrow();
    }
    expect(decodePlayers({ status: "ready", players: [player()] }).players[0]?.chapter_number).toBe(
      2,
    );
  });
});

describe("player labels", () => {
  it("keeps the label the player draws, as it draws it", () => {
    expect(playerLabel("1")).toBe("1");
    expect(playerLabel("S")).toBe("S");
    expect(playerLabel("🐉")).toBe("🐉");
    expect(playerLabel(undefined)).toBe("");
    expect(playerLabel("")).toBe("");
  });
  it("refuses labels that are not short plain text", () => {
    for (const bad of [" 1", "1\n", "x".repeat(17), 3, null])
      expect(() => playerLabel(bad)).toThrow();
  });
  it("names a chapter by its label, and says nothing without one", () => {
    expect(chapterText("2")).toBe("Chapter 2");
    expect(chapterText("")).toBe("");
  });
});

describe("livePosition", () => {
  it("counts on while playing and stops at the end", () => {
    expect(livePosition(10, 100, true, 4500)).toBe(14);
    expect(livePosition(98, 100, true, 9000)).toBe(100);
  });
  it("holds the report while paused or before any time has passed", () => {
    expect(livePosition(10, 100, false, 60000)).toBe(10);
    expect(livePosition(10, 100, true, -500)).toBe(10);
  });
});

describe("sleepMinutesSeconds", () => {
  it("accepts whole minutes up to twelve hours", () => {
    expect(sleepMinutesSeconds(1)).toBe(60);
    expect(sleepMinutesSeconds(720)).toBe(43200);
  });
  it("rejects anything else", () => {
    for (const value of [0, 721, 2.5, Number.NaN, null, "20"])
      expect(sleepMinutesSeconds(value)).toBeNull();
  });
});

describe("time left on a sleep timer", () => {
  const at = 1_800_000_000_000;
  const timer = { sleep_timer_active: true, sleep_timer_seconds: 320, sleep_timer_observed_at: at };
  it("counts down from the latest report", () => {
    expect(sleepLeft(timer, at)).toBe(320);
    expect(sleepLeft(timer, at + 5_900)).toBe(315);
    expect(sleepLeft(timer, at + 400_000)).toBe(0);
  });
  it("is unknown when the timer is off or its time left is", () => {
    expect(sleepLeft({ ...timer, sleep_timer_active: false }, at)).toBeNull();
    expect(sleepLeft({ ...timer, sleep_timer_seconds: null }, at)).toBeNull();
  });
});
