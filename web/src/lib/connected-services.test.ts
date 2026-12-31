import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ServiceError,
  connectService,
  decodeConnection,
  decodeItems,
  decodeServiceList,
  decodeSources,
  decodeStreams,
  getItems,
  getStreams,
  removeService,
  decodeReportsView,
} from "./connected-services";
import { connectError, kindLabel, lengthLabel, reasonLabel } from "./service-labels";

const connection = {
  id: 1,
  name: "Household audio",
  host: "192.168.1.10:7461",
  features: ["covers", "listeners"],
  has_key: true,
  last_status: "ok",
  last_at: 5,
  last_ok_at: 5,
  copies: false,
  reports: false,
};
const item = {
  id: "item-17",
  source: "shelf",
  kind: "audiobook",
  title: "The Lantern Boat",
  authors: ["Alex Reed"],
  narrators: ["Robin Lane"],
  added_at: 1793644200000,
  series: "The River Books #2",
  seconds: 17464,
  approximate: false,
  available: true,
  reason: "",
  cover_url: "/api/v1/services/1/items/item-17/cover",
  listeners: [{ id: "listener-1", label: "Sam" }],
  layouts: ["single"],
  parts: 21,
  files: false,
};
const stream = {
  title: "The Lantern Boat",
  url: "https://audio.example/s/k3P9xQ2a",
  format: "mp3",
};

describe("connected services' answers", () => {
  it("decodes a connection, and never carries a key or an address", () => {
    const decoded = decodeConnection({
      ...connection,
      key: "secret",
      address: "http://192.168.1.10:7461/apps/v1",
    });
    expect(decoded).toEqual(connection);
    expect(JSON.stringify(decoded)).not.toContain("secret");
    expect(JSON.stringify(decoded)).not.toContain("apps/v1");
    expect(decodeServiceList({ services: [connection], max: 8 }).services).toHaveLength(1);
    expect(() => decodeConnection({ ...connection, last_status: "it said: go away" })).toThrow();
    expect(() => decodeConnection({ ...connection, has_key: "yes" })).toThrow();
    expect(() => decodeServiceList({ services: "none", max: 8 })).toThrow();
  });

  it("reads a title whole, with when it was added and its series", () => {
    const decode = (change: object) =>
      decodeItems({ items: [{ ...item, ...change }], truncated: false, max: 2000 }).items[0];
    expect(decode({})).toEqual(item);
    expect(decode({ added_at: 0, series: "" })).toEqual({ ...item, added_at: 0, series: "" });
    expect(() => decode({ added_at: "2026-11-02" })).toThrow();
  });

  it("takes pictures only from this server's own addresses", () => {
    expect(decodeItems({ items: [item], truncated: false, max: 2000 }).items[0]?.cover_url).toBe(
      "/api/v1/services/1/items/item-17/cover",
    );
    expect(
      decodeSources({
        sources: [
          {
            id: "shelf",
            name: "Home bookshelf",
            kinds: ["audiobook"],
            icon_url: "/api/v1/services/1/sources/shelf/icon",
          },
        ],
      })[0]?.name,
    ).toBe("Home bookshelf");
    for (const cover_url of [
      "https://audio.example/cover.png",
      "//audio.example/c.png",
      "/api/v1/services/1/items/../../../auth/sessions",
      "/api/v1/artwork/x",
      "javascript:alert(1)",
    ]) {
      expect(() =>
        decodeItems({ items: [{ ...item, cover_url }], truncated: false, max: 2000 }),
      ).toThrow();
    }
    expect(() =>
      decodeSources({
        sources: [
          {
            id: "shelf",
            name: "Shelf",
            kinds: ["audiobook"],
            icon_url: "http://192.168.1.10/icon",
          },
        ],
      }),
    ).toThrow();
  });

  it("refuses titles that are not shaped as the server sends them", () => {
    for (const change of [
      { id: "a/b" },
      { id: "" },
      { kind: "hologram" },
      { layouts: ["triple"] },
      { listeners: [{ id: "bad id", label: "X" }] },
      { seconds: -1 },
      { available: "yes" },
    ]) {
      expect(() =>
        decodeItems({ items: [{ ...item, ...change }], truncated: false, max: 2000 }),
      ).toThrow();
    }
    expect(
      decodeItems({ items: [{ ...item, source: "" }], truncated: true, max: 2000 }),
    ).toMatchObject({ truncated: true, items: [{ source: "" }] });
  });

  it("takes a stream address only as http or https, with a format a card names or none", () => {
    expect(
      decodeStreams({
        streams: [stream, { ...stream, url: "http://192.168.1.10:7461/s/a", format: "" }],
      }),
    ).toHaveLength(2);
    for (const change of [
      { url: "ftp://audio.example/a" },
      { url: "javascript:alert(1)" },
      { url: "https://audio.example/a b" },
      { url: "" },
      { format: "ogg" },
    ]) {
      expect(() => decodeStreams({ streams: [{ ...stream, ...change }] })).toThrow();
    }
  });
});

describe("connected services' calls and words", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("asks for an address with the listener chosen, or with none", async () => {
    const sent: { url: string; method: string; body: string }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        sent.push({
          url,
          method: init?.method ?? "GET",
          body: typeof init?.body === "string" ? init.body : "",
        });
        return new Response(
          JSON.stringify(
            url.endsWith("/streams")
              ? { streams: [stream] }
              : { items: [item], truncated: false, max: 2000 },
          ),
          { status: 200 },
        );
      }),
    );
    expect(await getStreams(1, "item-17", "listener-1", "single")).toEqual([stream]);
    expect(await getStreams(1, "item-17", "", "single")).toEqual([stream]);
    expect((await getItems(1)).items).toHaveLength(1);
    await getItems(1, "shelf");
    expect(sent).toEqual([
      {
        url: "/api/v1/services/1/items/item-17/streams",
        method: "POST",
        body: JSON.stringify({ listener: "listener-1", layout: "single" }),
      },
      {
        url: "/api/v1/services/1/items/item-17/streams",
        method: "POST",
        body: JSON.stringify({ listener: "", layout: "single" }),
      },
      { url: "/api/v1/services/1/items", method: "GET", body: "" },
      { url: "/api/v1/services/1/items?source=shelf", method: "GET", body: "" },
    ]);
  });

  it("keeps the server's code for a failure, and the reason when a service refused", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () => new Response(JSON.stringify({ error: "service_key_refused" }), { status: 502 }),
      ),
    );
    const refused = await connectService({
      address: "http://192.168.1.10:7461",
      key: "k",
      name: "",
    }).catch((e: unknown) => e);
    expect(refused).toBeInstanceOf(ServiceError);
    expect((refused as ServiceError).code).toBe("service_key_refused");
    expect((refused as ServiceError).reason).toBe("key_refused");
    expect(new ServiceError("too_many_services").reason).toBe("");
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 204 })),
    );
    await expect(removeService(1)).resolves.toBeUndefined();
  });

  it("puts every reason and kind into words of its own, never the service's", () => {
    const said = new Set(
      [
        "unreachable",
        "timeout",
        "address_refused",
        "redirected",
        "key_refused",
        "not_granted",
        "no_catalog",
        "unavailable",
        "key_unreadable",
        "listener_unavailable",
        "not_found",
      ].map(reasonLabel),
    );
    expect(said.size).toBe(11);
    // Codes that only mean "this is not such a service" share one sentence, as does any code not yet known.
    expect(
      new Set(
        ["bad_answer", "too_large", "not_a_service", "refused", "something_new"].map(reasonLabel),
      ).size,
    ).toBe(1);
    expect(connectError("service_key_refused", 8)).toBe(reasonLabel("key_refused"));
    expect(connectError("service_not_found", 8)).toBe(reasonLabel("not_a_service"));
    expect(connectError("too_many_services", 8)).toContain("8");
    expect(connectError("invalid_service", 8)).toContain("http://");
    expect(connectError("", 8)).not.toBe("");
    expect(
      new Set(["audiobook", "music", "podcast", "radio", "video", "other"].map(kindLabel)).size,
    ).toBe(6);
  });

  it("says when a length is approximate, and nothing when there is none", () => {
    const decoded = decodeItems({ items: [item], truncated: false, max: 2000 }).items[0];
    if (!decoded) throw new Error("no title");
    const exact = lengthLabel(decoded),
      about = lengthLabel({ ...decoded, approximate: true });
    expect(exact).not.toBe("");
    expect(about).not.toBe(exact);
    expect(about).toContain(exact);
    expect(lengthLabel({ ...decoded, seconds: 0, approximate: true })).toBe("");
  });
});

describe("listening report settings", () => {
  it("reads the settings and the service's listeners, and refuses ids outside the contract", () => {
    const view = {
      settings: {
        enabled: true,
        who: [{ profile: 2, listener: "listener-1" }],
        default_listener: "",
        offline: false,
      },
      listeners: [{ id: "listener-1", label: "Sam" }],
      listeners_error: "",
    };
    expect(decodeReportsView(view)).toEqual(view);
    expect(() =>
      decodeReportsView({ ...view, settings: { ...view.settings, default_listener: "a b" } }),
    ).toThrow();
  });
});
