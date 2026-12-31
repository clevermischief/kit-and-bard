import { describe, expect, it } from "vitest";
import {
  invitationLocale,
  readInvitationMemory,
  rememberInvitation,
  type InvitationContext,
} from "./invitations";

const now = Date.UTC(2026, 10, 18);
const ask = { choice: "ask", nextAskAt: 0 } as const;
const context: InvitationContext = {
  contributionsOpen: true,
  setupComplete: true,
  accessible: true,
  selectedLocale: "en-US",
  preferredLocales: ["fr-CA", "fr"],
  locales: [
    { locale: "en-US", status: "source", total: 20, reviewed: 0 },
    { locale: "fr-FR", status: "beta", total: 20, reviewed: 5 },
    { locale: "fr-CA", status: "beta", total: 20, reviewed: 0 },
  ],
};

describe("translation invitations", () => {
  it("stays off during private beta, setup or denied dashboard access", () => {
    for (const flag of ["contributionsOpen", "setupComplete", "accessible"] as const) {
      expect(invitationLocale(ask, { ...context, [flag]: false }, now)).toBeNull();
    }
  });

  it("prefers the chosen locale and uses browser preferences only as a hint", () => {
    expect(invitationLocale(ask, context, now)).toBe("fr-CA");
    expect(invitationLocale(ask, { ...context, selectedLocale: "fr-FR" }, now)).toBe("fr-FR");
    expect(
      invitationLocale(ask, { ...context, preferredLocales: ["invalid!", "en-US"] }, now),
    ).toBeNull();
    expect(invitationLocale(ask, { ...context, preferredLocales: ["fr"] }, now)).toBe("fr-FR");
  });

  it("does not silently substitute another regional variant", () => {
    const locales = context.locales.filter((locale) => locale.locale !== "fr-CA");
    expect(
      invitationLocale(ask, { ...context, locales, preferredLocales: ["fr-CA"] }, now),
    ).toBeNull();
  });

  it("waits thirty days across languages and never overrides permanent opt-out", () => {
    const memory = rememberInvitation(undefined, "later", now);
    expect(invitationLocale(memory, context, memory.nextAskAt - 1)).toBeNull();
    expect(invitationLocale(memory, context, memory.nextAskAt)).toBe("fr-CA");
    expect(
      invitationLocale(rememberInvitation(undefined, "never", now), context, now + 10 ** 12),
    ).toBeNull();
    const stored = readInvitationMemory({ getItem: () => '{"choice":"never","version":999}' });
    expect(invitationLocale(stored, { ...context, selectedLocale: "fr-FR" }, now)).toBeNull();
  });

  it("skips fully reviewed locales and tolerates inaccessible browser storage", () => {
    const locales = context.locales.map((locale) => ({ ...locale, reviewed: locale.total }));
    expect(invitationLocale(ask, { ...context, locales }, now)).toBeNull();
    expect(readInvitationMemory({ getItem: () => "broken" })).toEqual(ask);
    const memory = rememberInvitation(
      {
        setItem: () => {
          throw new Error("blocked");
        },
      },
      "never",
      now,
    );
    expect(memory.choice).toBe("never");
  });
});
