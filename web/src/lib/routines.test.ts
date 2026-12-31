import { describe, expect, it, vi } from "vitest";
import {
  decodeRoutine,
  decodeRoutines,
  decodeRun,
  decodeStep,
  decodeToday,
  emptyRoutine,
  moveStep,
  newStep,
  routineInput,
  STEP_TYPES,
  toggleDay,
} from "./routines";
import {
  daysSummary,
  detailLabel,
  noteLabel,
  statusLabel,
  stepLabel,
  stepSummary,
  weekdayNames,
} from "./routine-labels";
import { watchPlayers } from "./player-stream";

const routine = {
  id: 3,
  revision: 2,
  updated_at: 1800000000000,
  name: "Bedtime",
  enabled: true,
  days: "1111100",
  times: ["19:30"],
  players: ["p1"],
  steps: [
    { type: "ramp", from: 6, level: 2, seconds: 600 },
    {
      type: "play",
      card_id: "c1",
      chapter_key: "01",
      track_key: "01",
      scope: "chapter",
      wait: true,
    },
  ],
};
const run = {
  id: 9,
  routine_id: 3,
  name: "Bedtime",
  player_id: "p1",
  scheduled: true,
  slot: "2026-10-30 19:30",
  status: "running",
  step: 1,
  step_count: 2,
  step_type: "play",
  notes: [{ code: "volume_limited", value: "7" }],
  started_at: 1800000000000,
};

describe("routines", () => {
  it("decodes routines, runs and today's plan", () => {
    const list = decodeRoutines({
      routines: [routine],
      max_routines: 50,
      max_steps: 30,
      max_times: 8,
    });
    expect(list.routines[0]?.steps[0]?.from).toBe(6);
    expect(decodeRun(run).notes[0]?.value).toBe("7");
    const today = decodeToday({
      player_id: "p1",
      planned: [
        {
          routine_id: 3,
          name: "Bedtime",
          slot: "2026-10-30 19:30",
          start_at: 1,
          status: "upcoming",
        },
      ],
    });
    expect(today.planned[0]?.status).toBe("upcoming");
  });

  it("rejects unknown kinds, statuses and out-of-range values", () => {
    expect(() => decodeStep({ type: "launch" })).toThrow();
    expect(() => decodeStep({ type: "volume", level: 17 })).toThrow();
    expect(() => decodeRun({ ...run, status: "<b>" })).toThrow();
    expect(() => decodeRoutine({ ...routine, steps: "x" })).toThrow();
    expect(() =>
      decodeToday({
        player_id: "p1",
        planned: [{ routine_id: 3, name: "x", slot: "s", start_at: 1, status: "later" }],
      }),
    ).toThrow();
  });

  it("makes valid new steps and edits copies", () => {
    for (const type of STEP_TYPES) expect(decodeStep(newStep(type)).type).toBe(type);
    const input = routineInput(decodeRoutine(routine));
    const first = input.steps[0];
    if (first) first.level = 9;
    expect(routine.steps[0]?.level).toBe(2);
    expect(moveStep(input.steps, 0, 1).map((s) => s.type)).toEqual(["play", "ramp"]);
    expect(moveStep(input.steps, 0, -1)).toBe(input.steps);
    expect(toggleDay("1111111", 6)).toBe("1111110");
    expect(emptyRoutine(["p1"]).players).toEqual(["p1"]);
  });

  it("labels codes without showing raw ones", () => {
    expect(stepLabel("ramp")).not.toBe("ramp");
    expect(statusLabel("made-up")).not.toBe("made-up");
    expect(detailLabel("")).toBe("");
    expect(detailLabel("card_inserted")).not.toBe("card_inserted");
    expect(noteLabel({ code: "volume_limited", value: "7" })).toContain("7");
    const summary = stepSummary(
      { type: "play", card_id: "c1" },
      () => "The Gruffalo",
      () => "",
    );
    expect(summary).toContain("The Gruffalo");
    expect(
      stepSummary(
        { type: "ramp", from: 6, level: 2, seconds: 600 },
        () => "",
        () => "",
      ),
    ).toContain("10");
    const names = weekdayNames("en-GB");
    expect(names[0]).toBe("Mon");
    expect(daysSummary("1010000", names)).toBe("Mon, Wed");
  });

  it("hears routine events on the player stream and ignores bad ones", () => {
    const stream = Object.assign(new EventTarget(), { close: vi.fn() });
    const routineEvent = vi.fn(),
      disconnected = vi.fn();
    const close = watchPlayers(
      () => {},
      disconnected,
      () => stream,
      routineEvent,
    );
    stream.dispatchEvent(
      new MessageEvent("routine", {
        data: '{"run_id":9,"routine_id":3,"player_id":"p1","status":"done","step":2}',
      }),
    );
    stream.dispatchEvent(new MessageEvent("routine", { data: '{"run_id":"x"}' }));
    expect(routineEvent).toHaveBeenCalledOnce();
    expect(disconnected).not.toHaveBeenCalled();
    close();
    stream.dispatchEvent(
      new MessageEvent("routine", {
        data: '{"run_id":9,"routine_id":3,"player_id":"p1","status":"done","step":2}',
      }),
    );
    expect(routineEvent).toHaveBeenCalledOnce();
  });
});
