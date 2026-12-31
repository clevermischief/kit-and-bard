import { describe, expect, it } from "vitest";
import { deviceOf } from "./device";

const WINDOWS =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36";
const ANDROID =
  "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Mobile Safari/537.36";
const ANDROID_TABLET =
  "Mozilla/5.0 (Linux; Android 14; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36";
const IPHONE =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1";
const MAC =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15";
const FIREFOX_LINUX = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0";

describe("deviceOf", () => {
  it("believes a browser that says whether it is mobile", () => {
    expect(
      deviceOf({ userAgent: WINDOWS, userAgentData: { mobile: false, platform: "Windows" } }),
    ).toBe("computer");
    expect(
      deviceOf({ userAgent: ANDROID, userAgentData: { mobile: true, platform: "Android" } }),
    ).toBe("phone");
    expect(
      deviceOf({
        userAgent: ANDROID_TABLET,
        userAgentData: { mobile: false, platform: "Android" },
      }),
    ).toBe("phone");
  });

  it("reads the user agent otherwise", () => {
    expect(deviceOf({ userAgent: IPHONE, maxTouchPoints: 5 })).toBe("phone");
    expect(deviceOf({ userAgent: MAC, maxTouchPoints: 0 })).toBe("computer");
    expect(deviceOf({ userAgent: MAC, maxTouchPoints: 5 })).toBe("phone"); // iPadOS Safari
    expect(deviceOf({ userAgent: FIREFOX_LINUX })).toBe("computer");
  });
});
