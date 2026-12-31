import { describe, expect, it } from "vitest";
import {
  activityRoute,
  childFromSlug,
  childSlug,
  pathForActivity,
  isActivityPath,
} from "./activity-route";
import { tabFromPath } from "./navigation";

describe("Activity addresses", () => {
  it("names each tab and opens Activity for all of them", () => {
    for (const [hash, view] of [
      ["/activity", "listening"],
      ["/activity/listening", "listening"],
      ["/activity/stats", "stats"],
      ["/activity/who-listened", "heard"],
      ["/activity/battery?player=p1", "battery"],
    ] as const) {
      expect(activityRoute(hash).view).toBe(view);
      expect(tabFromPath(hash)).toBe("activity");
    }
    expect(isActivityPath("/activityx")).toBe(false);
    expect(activityRoute("/activity/nope").view).toBe("listening");
  });

  it("writes only the choice a tab uses", () => {
    expect(pathForActivity({ view: "listening" })).toBe("/activity");
    expect(pathForActivity({ view: "battery", player: "a b" })).toBe(
      "/activity/battery?player=a+b",
    );
    expect(pathForActivity({ view: "battery", child: "ellie" })).toBe("/activity/battery");
    expect(pathForActivity({ view: "stats", child: "ellie", player: "p1" })).toBe(
      "/activity/stats?child=ellie",
    );
    expect(pathForActivity({ view: "heard", player: "p1" })).toBe("/activity/who-listened");
    expect(activityRoute(pathForActivity({ view: "stats", player: "a b" })).player).toBe("a b");
  });

  it("reads a child by name or number", () => {
    const children = [
      { id: 3, name: "Zoë Anne" },
      { id: 7, name: "Kit" },
    ];
    expect(childSlug("Zoë Anne")).toBe("zoe-anne");
    expect(childFromSlug("zoe-anne", children)).toBe(3);
    expect(childFromSlug("7", children)).toBe(7);
    expect(childFromSlug("9", children)).toBe(0);
    expect(childFromSlug("", children)).toBe(0);
  });
});
