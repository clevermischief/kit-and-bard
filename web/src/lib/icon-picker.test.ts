import { describe, expect, it } from "vitest";
import {
  decodeIconList,
  decodeWebIconCheck,
  iconName,
  imageFor,
  isWebAddress,
  browseIcons,
  type IconView,
} from "./icon-picker";

const list = {
  yoto_read_at: 1,
  uploads_read_at: 0,
  images_read: 1,
  images_total: 2,
  indexing: false,
  indexed_at: 5,
  icons: [
    {
      ref: "yoto:#moon",
      title: "Moon",
      sources: ["cards", "yoto"],
      image_url: "/api/v1/artwork/a",
      count: 2,
      uses: [{ card_id: "c1", card_title: "Bedtime", title: "Moonrise" }],
      same_as: ["yoto:#moon2"],
      group: 1,
      width: 16,
      height: 16,
      frames: 1,
    },
    {
      ref: "yoto:#up1",
      title: "",
      sources: ["uploads"],
      image_url: "/api/v1/artwork/b",
      count: 0,
      uses: [],
      same_as: [],
      group: 0,
      width: 0,
      height: 0,
      frames: 0,
    },
  ],
};

describe("icon picker", () => {
  it("decodes the catalogue and refuses images from elsewhere", () => {
    const decoded = decodeIconList(list);
    expect(decoded.icons).toHaveLength(2);
    expect(() =>
      decodeIconList({
        ...list,
        icons: [{ ...list.icons[0], image_url: "https://evil.example/x.png" }],
      }),
    ).toThrow();
    expect(() =>
      decodeIconList({ ...list, icons: [{ ...list.icons[0], sources: ["web"] }] }),
    ).toThrow();
    expect(() =>
      decodeIconList({ ...list, icons: [{ ...list.icons[0], ref: "javascript:alert(1)" }] }),
    ).toThrow();
  });

  it("filters by source and search", () => {
    const icons = decodeIconList(list).icons;
    const view: IconView = { source: "uploads", kind: "all", sort: "used", query: "" };
    expect(browseIcons(icons, view).map((i) => i.ref)).toEqual(["yoto:#up1"]);
    expect(
      browseIcons(icons, { ...view, source: "all", query: "moonrise" }).map((i) => i.ref),
    ).toEqual(["yoto:#moon"]);
    expect(icons.map(iconName)).toEqual(["Moon", ""]);
    expect(imageFor(icons, "yoto:#moon2")).toBe("/api/v1/artwork/a");
  });

  it("accepts only raster data previews from a web icon check", () => {
    const check = {
      status: "ok",
      format: "image/png",
      width: 20,
      height: 20,
      frames: 1,
      preview: "data:image/png;base64,AQI=",
      home_network: true,
      warnings: ["not_16x16"],
      checked_at: 5,
    };
    expect(decodeWebIconCheck(check).warnings).toEqual(["not_16x16"]);
    expect(() =>
      decodeWebIconCheck({ ...check, preview: "data:image/svg+xml;base64,AA==" }),
    ).toThrow();
    expect(() => decodeWebIconCheck({ ...check, preview: "https://evil.example/i.png" })).toThrow();
    expect(() => decodeWebIconCheck({ ...check, status: "maybe" })).toThrow();
  });

  it("knows a web address", () => {
    expect(isWebAddress("http://lab.home/moon.png")).toBe(true);
    expect(isWebAddress("ftp://lab.home/moon.png")).toBe(false);
    expect(isWebAddress("https://a b")).toBe(false);
  });
});

describe("icon browser order", () => {
  const icon = (
    ref: string,
    title: string,
    count: number,
    added: number,
    extra: { group?: number; frames?: number } = {},
  ) => ({
    ref,
    title,
    sources: ["library"],
    image_url: "",
    count,
    uses: [],
    same_as: [],
    group: extra.group ?? 0,
    width: 16,
    height: 16,
    frames: extra.frames ?? 1,
    added_at: added,
  });
  const icons = [
    icon("yoto:#b", "Bee", 5, 300),
    icon("yoto:#a", "Apple", 1, 100),
    icon("yoto:#u", "", 9, 0),
    icon("yoto:#z", "Zebra", 3, 200, { group: 4 }),
    icon("yoto:#z2", "Zebra two", 0, 0, { group: 4, frames: 3 }),
  ];
  const order = (sort: IconView["sort"], kind: IconView["kind"] = "all") =>
    browseIcons(icons, { source: "all", kind, sort, query: "" }).map((i) => i.ref);

  it("sorts by use, name and date both ways, unnamed and undated last", () => {
    expect(order("used")).toEqual(["yoto:#u", "yoto:#b", "yoto:#z", "yoto:#z2", "yoto:#a"]);
    expect(order("least")).toEqual(["yoto:#z2", "yoto:#z", "yoto:#a", "yoto:#b", "yoto:#u"]);
    expect(order("az")).toEqual(["yoto:#a", "yoto:#b", "yoto:#z", "yoto:#z2", "yoto:#u"]);
    expect(order("za")).toEqual(["yoto:#z2", "yoto:#z", "yoto:#b", "yoto:#a", "yoto:#u"]);
    expect(order("newest")).toEqual(["yoto:#b", "yoto:#z", "yoto:#z2", "yoto:#a", "yoto:#u"]);
    expect(order("oldest")).toEqual(["yoto:#a", "yoto:#z", "yoto:#z2", "yoto:#b", "yoto:#u"]);
  });

  it("keeps still or moving icons", () => {
    expect(order("used", "moving")).toEqual(["yoto:#z2"]);
    expect(order("used", "still")).not.toContain("yoto:#z2");
  });
});
