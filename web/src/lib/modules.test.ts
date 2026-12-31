import { describe, expect, it } from "vitest";
import { parseModules } from "./modules";
import { parseBoot } from "./boot";
import {
  pathForPlayer,
  pathForTab,
  addressParam,
  moduleTab,
  navOwner,
  navTabs,
  playerFromPath,
  settingsSection,
  tabFromPath,
} from "./navigation";

describe("workspace boundaries", () => {
  it("keeps defaults and rejects invalid module evidence", () => {
    expect(parseModules(undefined)).toEqual(["players", "studio"]);
    expect(parseBoot('{"modules":["studio"]}').modules).toEqual(["studio"]);
    for (const value of [[], ["unknown"], ["players", "players"], "studio"])
      expect(parseModules(value)).toEqual([]);
  });

  it("opens single workspaces directly and rejects disabled hash routes", () => {
    expect(moduleTab("", false, true, false, true)).toBe("studio");
    for (const hash of ["/players", "/library", "/activity", "/settings/status"])
      expect(moduleTab(hash, false, true, false, true)).toBe("studio");
    expect(moduleTab("/studio", true, false, true, true)).toBe("players");
    expect(moduleTab("/studio", true, true, false, true)).toBe("studio");
    expect(moduleTab("/studio", false, true, false, false)).toBe("settings");
    expect(moduleTab("/settings", false, true, false, true)).toBe("settings");
  });

  it("routes Pixel Lab inside Studio and keeps what a page shows after ?", () => {
    expect(tabFromPath("/studio/pixel")).toBe("pixel");
    expect(tabFromPath("/studio/pixel?draft=4&chapter=02")).toBe("pixel");
    expect(pathForTab("pixel")).toBe("/studio/pixel");
    expect(addressParam("/studio/pixel?draft=4&chapter=02", "chapter")).toBe("02");
    expect(addressParam("/studio/pixel", "draft")).toBe("");
    expect(moduleTab("/studio/pixel", false, true, false, true)).toBe("pixel");
    expect(moduleTab("/studio/pixel", true, false, true, true)).toBe("players");
  });

  it("shows one bar per mode with Settings in the header and Pixel Lab under Studio", () => {
    expect(navTabs(true, true)).toEqual(["players", "library", "routines", "activity", "studio"]);
    expect(navTabs(true, false)).toEqual(["players", "library", "routines", "activity"]);
    expect(navTabs(false, true)).toEqual(["studio", "pixel"]);
    expect(navOwner("pixel", true, true)).toBe("studio");
    expect(navOwner("pixel", false, true)).toBe("pixel");
    expect(navOwner("status", true, true)).toBe("settings");
  });

  it("opens Settings' own pages and ignores unknown ones", () => {
    expect(tabFromPath("/settings/players")).toBe("settings");
    expect(settingsSection("/settings/players")).toBe("players");
    expect(settingsSection("/settings")).toBeNull();
    expect(settingsSection("/settings/nothing")).toBeNull();
    expect(tabFromPath("/settings/nothing")).toBeNull();
    expect(tabFromPath("/settings/status")).toBe("status");
  });

  it("opens one player's page under Players", () => {
    expect(pathForPlayer("dev 1")).toBe("/players/dev%201");
    expect(playerFromPath(pathForPlayer("dev 1"))).toBe("dev 1");
    expect(playerFromPath("/players/abc?section=settings")).toBe("abc");
    expect(tabFromPath("/players/abc")).toBe("players");
    expect(moduleTab("/players/abc", true, false, true, true)).toBe("players");
    expect(moduleTab("/players/abc", false, true, false, true)).toBe("studio");
    expect(navOwner("players", true, true)).toBe("players");
    for (const hash of [
      "/players",
      "/players/",
      "/players//",
      "/players/a%2Fb",
      "/players/a+b",
      "/players/%E0%B4%B",
      "/players/a%00b",
      "/players/" + "x".repeat(129),
      "/library/abc",
    ]) {
      expect(playerFromPath(hash)).toBe("");
    }
    expect(tabFromPath("/players/")).toBe("players"); // a trailing "/" is the same page
  });
});
