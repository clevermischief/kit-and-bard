import { describe, expect, it } from "vitest";
import { block, decodeKey, endpointID, type PushEnvironment } from "./push";

const ready: PushEnvironment = {
  secure: true,
  serviceWorker: true,
  pushManager: true,
  notification: true,
  permission: "default",
  appleMobile: false,
  standalone: false,
};

describe("push", () => {
  it("says why a browser cannot turn push on", () => {
    expect(block(ready, "key")).toBe("");
    expect(block(ready, "")).toBe("no_https");
    expect(block({ ...ready, secure: false }, "key")).toBe("no_https");
    expect(block({ ...ready, appleMobile: true }, "key")).toBe("install_first");
    expect(block({ ...ready, appleMobile: true, standalone: true }, "key")).toBe("");
    expect(block({ ...ready, pushManager: false }, "key")).toBe("unsupported");
    expect(block({ ...ready, permission: "denied" }, "key")).toBe("blocked");
  });

  it("decodes the server key from base64url", () => {
    expect(Array.from(decodeKey("BP8A_w"))).toEqual([4, 255, 0, 255]);
  });

  it("names an endpoint the way the server does", async () => {
    // First 16 bytes of SHA-256("abc").
    expect(await endpointID("abc")).toBe("ba7816bf8f01cfea414140de5dae2223");
  });
});
