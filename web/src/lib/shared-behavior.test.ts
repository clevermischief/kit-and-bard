import { afterEach, expect, it, vi } from "vitest";
import { dashboardJSON, UNREACHABLE } from "./api";
import { durationText } from "./format";
import { dateTime } from "./time-format";
import { getLibrary, matchesSearch, pickerCards, searchTerms } from "./library";
import { PreferenceDraft } from "./preference-draft.svelte";
import { TodaySchedule } from "./routine-today.svelte";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("sends one mutation and preserves empty responses, feature errors, malformed JSON and aborts", async () => {
  const fetcher = vi.fn();
  vi.stubGlobal("fetch", fetcher);
  const call = dashboardJSON((code, details) => new Error(code + "/" + String(details["step"])));
  fetcher.mockResolvedValueOnce(new Response(null, { status: 204 }));
  expect(await call("/resource", "DELETE")).toBeNull();
  expect(fetcher).toHaveBeenCalledExactlyOnceWith(
    "/resource",
    expect.objectContaining({
      method: "DELETE",
      body: "{}",
      credentials: "same-origin",
      cache: "no-store",
    }),
  );
  fetcher.mockResolvedValueOnce(Response.json({ ok: true }));
  expect(await call("/resource", "POST", null)).toEqual({ ok: true });
  expect(fetcher).toHaveBeenLastCalledWith("/resource", expect.objectContaining({ body: "null" }));
  fetcher.mockResolvedValueOnce(Response.json({ error: "conflict", step: 2 }, { status: 409 }));
  await expect(call("/resource", "PUT", {})).rejects.toThrow("conflict/2");
  fetcher.mockResolvedValueOnce(new Response("broken", { status: 500 }));
  await expect(call("/resource", "GET")).rejects.toThrow("request_failed/undefined");
  fetcher.mockResolvedValueOnce(new Response("{"));
  await expect(call("/resource", "GET")).rejects.toThrow();
  fetcher.mockRejectedValueOnce(new TypeError());
  await expect(call("/resource", "GET")).rejects.toThrow(UNREACHABLE);
  const controller = new AbortController();
  controller.abort();
  fetcher.mockRejectedValueOnce(controller.signal.reason);
  await expect(getLibrary(false, controller.signal)).rejects.toBe(controller.signal.reason);
  expect(fetcher).toHaveBeenLastCalledWith(
    "/api/v1/library",
    expect.objectContaining({ signal: controller.signal }),
  );
});

it("keeps a selected title and uses Library search for accents, transpositions and multiple words", () => {
  const base = {
    author: "",
    series: "",
    description: "",
    kind: "official",
    cover_url: "",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
  };
  const cards = ["Café Stories", "Other", "Unrelated"].map((title, i) => ({
    ...base,
    title,
    id: String(i),
  }));
  expect(matchesSearch(cards[0]?.title ?? "", searchTerms("sotries cafe"))).toBe(true);
  expect(pickerCards(cards, "sotries cafe", "1").map((c) => c.id)).toEqual(["0", "1"]);
  expect(pickerCards(cards, "", "1")).toHaveLength(3);
});

it("formats regional household clocks and distinguishes the different duration displays", () => {
  const instant = new Date("2026-03-08T05:05:00Z");
  const options = { timeZone: "America/New_York", timeStyle: "short" } as const;
  expect(dateTime(options, "en-US").format(instant)).toMatch(/12:05.*AM/);
  expect(dateTime(options, "en-GB").format(instant)).toBe("00:05");
  for (const [n, style, expected] of [
    [0, "inspector", "00:00"],
    [59.6, "media", "1:00"],
    [59.6, "seek", "0:59"],
    [3599, "inspector", "59:59"],
    [3600, "runtime", "1:00:00"],
    [3661, "seek", "61:01"],
    [3661, "inspector", "1:01:01"],
  ] as const) {
    expect(durationText(n, style, "en-GB")).toBe(expected);
  }
});

it("keeps conflicting preference edits until reload and saves the full revision", async () => {
  const player = {
    id: "a",
    name: "Alpha",
    alias: "",
    hidden: false,
    shell_colour: "white",
    history_paused: false,
  };
  const value = { revision: 5, players: [player, { ...player, id: "b", hidden: true }] };
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(Response.json(value))
    .mockResolvedValueOnce(new Response(null, { status: 409 }))
    .mockResolvedValueOnce(Response.json({ ...value, revision: 6 }));
  vi.stubGlobal("fetch", fetcher);
  const form = new PreferenceDraft();
  await form.load();
  const row = form.draft?.players[0];
  if (!row) throw new Error("missing player");
  form.change(row, { alias: "Edited", history_paused: true, shell_colour: "purple" });
  await form.save({ preventDefault() {} } as SubmitEvent);
  expect(form.error).toBe("conflict");
  expect(form.draft?.players[0]?.alias).toBe("Edited");
  const [, init] = fetcher.mock.calls[1] ?? [];
  expect(JSON.parse(String(init.body))).toMatchObject({
    revision: 5,
    players: [
      { id: "a", alias: "Edited", history_paused: true, shell_colour: "purple" },
      { id: "b", hidden: true },
    ],
  });
  await form.load();
  expect(form.draft?.revision).toBe(6);
  expect(form.draft?.players[0]?.alias).toBe("");
});

it("debounces routine events, keeps prior rows on failure, discards old players and stops polling on teardown", async () => {
  vi.useFakeTimers();
  const item = {
    routine_id: 1,
    name: "Bedtime",
    slot: "19:30",
    start_at: 1000,
    status: "upcoming",
  };
  const view = { player_id: "a", timezone: "Europe/Berlin", planned: [item] };
  let resolve!: (response: Response) => void;
  const delayed = new Promise<Response>((done) => {
    resolve = done;
  });
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(Response.json(view))
    .mockRejectedValueOnce(new TypeError())
    .mockReturnValueOnce(delayed)
    .mockResolvedValueOnce(Response.json({ ...view, player_id: "b", planned: [] }));
  vi.stubGlobal("fetch", fetcher);
  const schedule = new TodaySchedule();
  const stop = schedule.watch("a");
  schedule.refresh()();
  schedule.refresh();
  await vi.advanceTimersByTimeAsync(250);
  expect(schedule.planned).toEqual([item]);
  await vi.advanceTimersByTimeAsync(60_000);
  expect(schedule.failed).toBe(true);
  expect(schedule.planned).toEqual([item]);
  schedule.refresh();
  await vi.advanceTimersByTimeAsync(250);
  stop();
  const finish = schedule.watch("b");
  schedule.refresh();
  await vi.advanceTimersByTimeAsync(250);
  resolve(Response.json(view));
  await vi.advanceTimersByTimeAsync(1);
  expect(schedule.planned).toEqual([]);
  expect(schedule.failed).toBe(false);
  finish();
  await vi.advanceTimersByTimeAsync(120_000);
  expect(fetcher).toHaveBeenCalledTimes(4);
});

it("sends one Skip or Stop while a schedule action is pending and refreshes after it", async () => {
  const item = {
    routine_id: 1,
    name: "Bedtime",
    slot: "19:30",
    start_at: 1000,
    status: "upcoming",
  };
  const fetcher = vi.fn();
  vi.stubGlobal("fetch", fetcher);
  const schedule = new TodaySchedule(),
    stop = schedule.watch("a");
  for (const planned of [item, { ...item, status: "running", run_id: 2 }]) {
    fetcher
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(Response.json({ player_id: "a", planned: [] }));
    await Promise.all([schedule.act(planned), schedule.act(planned)]);
  }
  expect(fetcher.mock.calls.map(([path, options]) => [path, options.method])).toEqual([
    ["/api/v1/routines/1/skip", "POST"],
    ["/api/v1/routines/today?player=a", "GET"],
    ["/api/v1/routines/runs/2/cancel", "POST"],
    ["/api/v1/routines/today?player=a", "GET"],
  ]);
  stop();
});
