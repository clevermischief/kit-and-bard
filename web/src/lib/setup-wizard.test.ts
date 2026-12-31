import { describe, expect, it } from "vitest";
import {
  canContinue,
  firstStep,
  next,
  previous,
  progress,
  readMemory,
  initialGuide,
  steps,
  writeMemory,
} from "./setup-wizard";

const session = {
  players: true,
  accessible: true,
  loading: false,
  account: "not_linked",
  studio: "not_linked",
};

describe("setup guide", () => {
  it("opens until the account is linked, and stays open once started", () => {
    expect(initialGuide("", session)).toBe("open");
    expect(initialGuide("", { ...session, account: "ok" })).toBe("skip");
    expect(initialGuide("started", { ...session, account: "ok" })).toBe("open");
    expect(initialGuide("later", session)).toBe("skip");
    expect(initialGuide("done", session)).toBe("skip");
    expect(initialGuide("", { ...session, loading: true })).toBe("skip");
    expect(initialGuide("", { ...session, accessible: false })).toBe("skip");
    expect(initialGuide("", { ...session, players: false })).toBe("skip");
  });

  it("supports a Studio-only setup guide without blocking initial Studio browsing", () => {
    const studioOnly = {
      players: false,
      studioEnabled: true,
      accessible: true,
      loading: false,
      account: "not_required",
      studio: "not_linked",
    };
    expect(initialGuide("", studioOnly)).toBe("skip");
    expect(initialGuide("started", studioOnly)).toBe("open");
    expect(initialGuide("started", { ...studioOnly, studio: "ok" })).toBe("open");
    expect(initialGuide("started", { ...studioOnly, studio: "needs_sign_in" })).toBe("later");
    expect(initialGuide("", { ...studioOnly, studio: "needs_sign_in" })).toBe("skip");

    const list = steps(true, true, false);
    expect(list).toEqual(["studio_why", "studio_signin", "https", "checkin"]);
    expect(progress(list, "studio_why")).toEqual({ before: true, step: 1, total: 3 });
    expect(progress(list, "studio_signin")).toEqual({ before: false, step: 1, total: 3 });
    expect(progress(list, "https")).toEqual({ before: false, step: 2, total: 3 });
    expect(progress(list, "checkin")).toEqual({ before: false, step: 3, total: 3 });
    expect(firstStep(list, { players: false, studio: false })).toBe("studio_why");
    expect(firstStep(list, { players: false, studio: true })).toBe("https");
    expect(canContinue("studio_signin", { players: false, studio: false })).toBe(false);
    expect(canContinue("studio_signin", { players: false, studio: true })).toBe(true);
  });

  it("keeps a returning household out of setup, even in a fresh browser or an unfinished guide", () => {
    for (const memory of ["", "started", "later", "done"] as const) {
      expect(initialGuide(memory, { ...session, account: "needs_sign_in" })).toBe(
        memory === "started" ? "later" : "skip",
      );
      expect(initialGuide(memory, { ...session, account: "ok", studio: "needs_sign_in" })).toBe(
        memory === "started" ? "later" : "skip",
      );
      expect(initialGuide(memory, { ...session, account: "" })).toBe("skip");
    }
  });

  it("signs in first, each app after its explanation, then the address", () => {
    expect(steps(false, false)).toEqual([
      "players_why",
      "players_signin",
      "https",
      "alerts",
      "checkin",
    ]);
    expect(steps(true, true)).toEqual([
      "players_why",
      "players_signin",
      "studio_why",
      "studio_signin",
      "https",
      "timezone",
      "alerts",
      "checkin",
    ]);
  });

  it("numbers only the real steps, with each explanation before its sign-in", () => {
    const list = steps(true, false);
    expect(progress(list, "players_why")).toEqual({ before: true, step: 1, total: 5 });
    expect(progress(list, "players_signin")).toEqual({ before: false, step: 1, total: 5 });
    expect(progress(list, "studio_why")).toEqual({ before: true, step: 2, total: 5 });
    expect(progress(list, "studio_signin")).toEqual({ before: false, step: 2, total: 5 });
    expect(progress(list, "https")).toEqual({ before: false, step: 3, total: 5 });
    expect(progress(steps(false, false), "https")).toEqual({ before: false, step: 2, total: 4 });
  });

  it("resumes at the first app still to sign in and moves through the steps", () => {
    const both = steps(true, true),
      one = steps(false, false);
    expect(firstStep(both, { players: false, studio: false })).toBe("players_why");
    expect(firstStep(both, { players: true, studio: false })).toBe("studio_why");
    expect(firstStep(both, { players: true, studio: true })).toBe("https");
    expect(firstStep(one, { players: true, studio: false })).toBe("https");
    expect(next(one, "players_signin")).toBe("https");
    expect(next(one, "alerts")).toBe("checkin");
    expect(next(one, "checkin")).toBeUndefined();
    expect(previous(one, "players_why")).toBeUndefined();
    expect(previous(both, "alerts")).toBe("timezone");
  });

  it("holds each sign-in until its account is linked", () => {
    expect(canContinue("players_why", { players: false, studio: false })).toBe(true);
    expect(canContinue("players_signin", { players: false, studio: true })).toBe(false);
    expect(canContinue("players_signin", { players: true, studio: false })).toBe(true);
    expect(canContinue("studio_signin", { players: true, studio: false })).toBe(false);
    expect(canContinue("studio_signin", { players: true, studio: true })).toBe(true);
    expect(canContinue("https", { players: false, studio: false })).toBe(true);
  });

  it("remembers in this browser, and survives storage that throws", () => {
    const store = new Map<string, string>();
    const storage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => {
        store.set(k, v);
      },
    };
    writeMemory(storage, "later");
    expect(readMemory(storage)).toBe("later");
    store.set("kb-setup-guide", "nonsense");
    expect(readMemory(storage)).toBe("");
    const broken = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    };
    expect(readMemory(broken)).toBe("");
    expect(() => writeMemory(broken, "done")).not.toThrow();
  });
});
