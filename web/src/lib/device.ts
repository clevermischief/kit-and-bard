// What kind of device this browser runs on, so connection notices say "this phone" or
// "this computer". Browsers that say (Chrome, Edge) answer through
// userAgentData.mobile; the rest are read from the user agent. Tablets count as phones:
// they move between networks and may have mobile data, as phones do.
export type Device = "phone" | "computer";

interface NavigatorLike {
  userAgent: string;
  maxTouchPoints?: number;
  userAgentData?: { mobile?: boolean; platform?: string };
}

const MOBILE_AGENT = /Android|iPhone|iPad|iPod|Mobile|Silk|Kindle/i;

export function deviceOf(nav: NavigatorLike): Device {
  const data = nav.userAgentData;
  if (data?.mobile) return "phone";
  if (data && data.platform !== "Android") return "computer"; // an Android tablet says mobile: false
  if (MOBILE_AGENT.test(nav.userAgent)) return "phone";
  // iPadOS Safari asks for desktop pages and says it is a Mac; only touch gives it away.
  if (/Macintosh/.test(nav.userAgent) && (nav.maxTouchPoints ?? 0) > 1) return "phone";
  return "computer";
}

let known: Device | undefined;

/** This browser's device, read once. */
export function thisDevice(): Device {
  known ??=
    typeof navigator === "undefined" ? "phone" : deviceOf(navigator as unknown as NavigatorLike);
  return known;
}
