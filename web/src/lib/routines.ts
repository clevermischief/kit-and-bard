// Routines: saved definitions, Run now, the run log and each player's plan for today.
// The server validates every save; these decoders only accept what it sends.
import { dashboardJSON, record } from "./api";
import type {
  Note,
  RoutineEvent,
  RoutineInput,
  RoutineList,
  RoutinePlanned,
  RoutineRunPage,
  RoutineRunView,
  RoutineToday,
  RoutineView,
  Step,
} from "./api/types.gen";

export const STEP_TYPES = [
  "volume",
  "ramp",
  "light",
  "play",
  "next",
  "wait",
  "sleep",
  "pauses",
  "routine",
  "stop",
] as const;
export type StepType = (typeof STEP_TYPES)[number];
export const RUN_STATUSES = [
  "waiting",
  "running",
  "done",
  "yielded",
  "cancelled",
  "superseded",
  "skipped",
  "interrupted",
  "failed",
] as const;
const PLAN_STATUSES = ["upcoming", "due", "missed", ...RUN_STATUSES] as const;
const MAX_ID = Number.MAX_SAFE_INTEGER;

export class RoutineError extends Error {
  constructor(
    readonly code: string,
    readonly field = "",
    readonly step = 0,
  ) {
    super(code);
  }
}

function integer(value: unknown, min: number, max: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function optionalInteger(value: unknown, min: number, max: number): number | undefined {
  return value === undefined ? undefined : integer(value, min, max);
}

function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max: number, allowed?: readonly string[]): string {
  if (typeof value !== "string" || value.length > max || (allowed && !allowed.includes(value)))
    throw new Error("invalid_response");
  return value;
}

function optionalText(value: unknown, max: number): string | undefined {
  return value === undefined ? undefined : text(value, max);
}

function list<T>(value: unknown, max: number, item: (value: unknown) => T): T[] {
  if (!Array.isArray(value) || value.length > max) throw new Error("invalid_response");
  return value.map(item);
}

export function decodeStep(value: unknown): Step {
  const row = record(value);
  const step: Step = { type: text(row["type"], 20, STEP_TYPES) };
  const numbers = {
    level: [0, 16],
    seconds: [0, 43200],
    pauses: [1, 20],
    after_seconds: [0, 10800],
    routine_id: [1, MAX_ID],
  } as const;
  for (const [key, [min, max]] of Object.entries(numbers)) {
    const n = optionalInteger(row[key], min, max);
    if (n !== undefined) step[key as keyof typeof numbers] = n;
  }
  if (row["from"] !== undefined && row["from"] !== null) step.from = integer(row["from"], 0, 16);
  for (const key of ["colour", "card_id", "chapter_key", "track_key", "scope"] as const) {
    const s = optionalText(row[key], 128);
    if (s !== undefined) step[key] = s;
  }
  if (row["wait"] !== undefined) step.wait = flag(row["wait"]);
  return step;
}

export function decodeRoutine(value: unknown): RoutineView {
  const row = record(value);
  return {
    id: integer(row["id"], 1, MAX_ID),
    revision: integer(row["revision"], 1, MAX_ID),
    updated_at: integer(row["updated_at"], 0, MAX_ID),
    name: text(row["name"], 240),
    enabled: flag(row["enabled"]),
    days: text(row["days"], 7),
    times: list(row["times"], 8, (t) => text(t, 5)),
    players: list(row["players"], 64, (p) => text(p, 128)),
    steps: list(row["steps"], 30, decodeStep),
  };
}

export function decodeRoutines(value: unknown): RoutineList {
  const row = record(value);
  return {
    routines: list(row["routines"], 200, decodeRoutine),
    max_routines: integer(row["max_routines"], 1, 1000),
    max_steps: integer(row["max_steps"], 1, 1000),
    max_times: integer(row["max_times"], 1, 100),
  };
}

function decodeNote(value: unknown): Note {
  const row = record(value);
  const note: Note = { code: text(row["code"], 40) };
  const v = optionalText(row["value"], 128);
  if (v !== undefined) note.value = v;
  const at = optionalInteger(row["at"], 0, MAX_ID);
  if (at !== undefined) note.at = at;
  return note;
}

export function decodeRun(value: unknown): RoutineRunView {
  const row = record(value);
  const run: RoutineRunView = {
    id: integer(row["id"], 1, MAX_ID),
    routine_id: integer(row["routine_id"], 1, MAX_ID),
    name: text(row["name"], 240),
    player_id: text(row["player_id"], 128),
    scheduled: flag(row["scheduled"]),
    status: text(row["status"], 20, RUN_STATUSES),
    step: integer(row["step"], -1, 100),
    step_count: integer(row["step_count"], 0, 100),
    notes: list(row["notes"], 20, decodeNote),
    started_at: integer(row["started_at"], 0, MAX_ID),
  };
  const slot = optionalText(row["slot"], 16),
    stepType = optionalText(row["step_type"], 20),
    detail = optionalText(row["detail"], 40);
  if (slot !== undefined) run.slot = slot;
  if (stepType !== undefined) run.step_type = stepType;
  if (detail !== undefined) run.detail = detail;
  const ended = optionalInteger(row["ended_at"], 0, MAX_ID);
  if (ended !== undefined) run.ended_at = ended;
  return run;
}

function decodePlanned(value: unknown): RoutinePlanned {
  const row = record(value);
  const planned: RoutinePlanned = {
    routine_id: integer(row["routine_id"], 1, MAX_ID),
    name: text(row["name"], 240),
    slot: text(row["slot"], 16),
    start_at: integer(row["start_at"], 0, MAX_ID),
    status: text(row["status"], 20, PLAN_STATUSES),
  };
  const run = optionalInteger(row["run_id"], 1, MAX_ID);
  if (run !== undefined) planned.run_id = run;
  return planned;
}

export function decodeToday(value: unknown): RoutineToday {
  const row = record(value);
  return {
    ...(row["timezone"] === undefined ? {} : { timezone: text(row["timezone"], 64) }),
    player_id: text(row["player_id"], 128),
    planned: list(row["planned"], 400, decodePlanned),
  };
}

export function decodeRoutineEvent(value: unknown): RoutineEvent {
  const row = record(value);
  return {
    run_id: integer(row["run_id"], 1, MAX_ID),
    routine_id: integer(row["routine_id"], 1, MAX_ID),
    player_id: text(row["player_id"], 128),
    status: text(row["status"], 20, RUN_STATUSES),
    step: integer(row["step"], -1, 100),
  };
}

// call keeps the server's error code, and a validation error's field and step.
const call = dashboardJSON(
  (code, row) =>
    new RoutineError(
      code,
      typeof row["field"] === "string" ? row["field"] : "",
      typeof row["step"] === "number" ? row["step"] : 0,
    ),
);

export async function getRoutines(): Promise<RoutineList> {
  return decodeRoutines(await call("/api/v1/routines", "GET"));
}
export async function createRoutine(input: RoutineInput): Promise<RoutineView> {
  return decodeRoutine(await call("/api/v1/routines", "POST", input));
}
export async function updateRoutine(id: number, input: RoutineInput): Promise<RoutineView> {
  return decodeRoutine(await call(`/api/v1/routines/${id}`, "PUT", input));
}
export async function deleteRoutine(id: number): Promise<void> {
  await call(`/api/v1/routines/${id}`, "DELETE");
}
export async function runRoutine(id: number, player: string): Promise<number> {
  return integer(
    record(await call(`/api/v1/routines/${id}/run`, "POST", { player_id: player }))["run_id"],
    1,
    MAX_ID,
  );
}
export async function skipStartTime(id: number, player: string, slot: string): Promise<void> {
  await call(`/api/v1/routines/${id}/skip`, "POST", { player_id: player, slot });
}
export async function steerRun(id: number, action: "cancel" | "skip"): Promise<void> {
  await call(`/api/v1/routines/runs/${id}/${action}`, "POST");
}
export async function getRuns(player = "", before?: RoutineRunView): Promise<RoutineRunPage> {
  const query = new URLSearchParams({ limit: "30" });
  if (player) query.set("player", player);
  if (before) {
    query.set("before", String(before.started_at));
    query.set("before_id", String(before.id));
  }
  const row = record(await call(`/api/v1/routines/runs?${query}`, "GET"));
  return { runs: list(row["runs"], 200, decodeRun) };
}
export async function getToday(player: string, signal?: AbortSignal): Promise<RoutineToday> {
  return decodeToday(
    await call(
      `/api/v1/routines/today?${new URLSearchParams({ player })}`,
      "GET",
      undefined,
      signal,
    ),
  );
}

// A new step of each kind starts with values the server accepts.
export function newStep(type: StepType): Step {
  switch (type) {
    case "volume":
      return { type, level: 6 };
    case "ramp":
      return { type, level: 3, seconds: 600 };
    case "light":
      return { type, colour: "#ff9a3c" };
    case "play":
    case "next":
      return { type, card_id: "", wait: false };
    case "wait":
      return { type, seconds: 300 };
    case "sleep":
      return { type, seconds: 1800 };
    case "pauses":
      return { type, pauses: 2, seconds: 300, after_seconds: 0 };
    default:
      return { type };
  }
}

export function emptyRoutine(players: string[]): RoutineInput {
  return {
    name: "",
    enabled: true,
    days: "1111111",
    times: ["19:00"],
    players,
    steps: [newStep("volume"), newStep("play")],
  };
}

export function routineInput(view: RoutineView): RoutineInput {
  return {
    revision: view.revision,
    name: view.name,
    enabled: view.enabled,
    days: view.days,
    times: [...view.times],
    players: [...view.players],
    steps: view.steps.map((step) => ({ ...step })),
  };
}

export const toggleDay = (days: string, index: number): string =>
  days.slice(0, index) + (days[index] === "1" ? "0" : "1") + days.slice(index + 1);

export function moveStep(steps: Step[], index: number, by: -1 | 1): Step[] {
  const target = index + by,
    a = steps[index],
    b = steps[target];
  if (!a || !b) return steps;
  const next = [...steps];
  next[index] = b;
  next[target] = a;
  return next;
}

export const active = (status: string): boolean => status === "waiting" || status === "running";
