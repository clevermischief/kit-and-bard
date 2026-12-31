// Browser-only preferences. No language list, identity or reminder state goes to a server.
export type InvitationMemory = { choice: "ask" | "later" | "never"; nextAskAt: number };
export interface TranslationNeed {
  locale: string;
  total: number;
  reviewed: number;
  status: string;
}
export interface InvitationContext {
  contributionsOpen: boolean;
  setupComplete: boolean;
  accessible: boolean;
  selectedLocale: string;
  preferredLocales: readonly string[];
  locales: readonly TranslationNeed[];
}

const KEY = "kb-translation-invitations";
const MONTH = 30 * 24 * 60 * 60 * 1000;

export function readInvitationMemory(
  storage: Pick<Storage, "getItem"> | undefined,
): InvitationMemory {
  try {
    const parsed: unknown = JSON.parse(storage?.getItem(KEY) ?? "null");
    if (parsed && typeof parsed === "object" && "choice" in parsed) {
      // Never is independent of locale, release and schema changes.
      if (parsed.choice === "never") return { choice: "never", nextAskAt: 0 };
      if (
        parsed.choice === "later" &&
        "nextAskAt" in parsed &&
        typeof parsed.nextAskAt === "number" &&
        Number.isSafeInteger(parsed.nextAskAt) &&
        parsed.nextAskAt >= 0
      ) {
        return { choice: "later", nextAskAt: parsed.nextAskAt };
      }
    }
  } catch {
    /* Blocked or malformed storage: public invitations remain session-only. */
  }
  return { choice: "ask", nextAskAt: 0 };
}

export function rememberInvitation(
  storage: Pick<Storage, "setItem"> | undefined,
  choice: "later" | "never",
  now: number,
): InvitationMemory {
  const memory: InvitationMemory = { choice, nextAskAt: choice === "later" ? now + MONTH : 0 };
  try {
    storage?.setItem(KEY, JSON.stringify(memory));
  } catch {
    /* The caller still keeps the session preference. */
  }
  return memory;
}

function canonical(locale: string): string {
  try {
    return Intl.getCanonicalLocales(locale)[0] ?? "";
  } catch {
    return "";
  }
}

/** One invitation across all locales, on a visit only. Preferred languages are a hint about interest. */
export function invitationLocale(
  memory: InvitationMemory,
  context: InvitationContext,
  now: number,
): string | null {
  if (!context.contributionsOpen || !context.setupComplete || !context.accessible) return null;
  if (memory.choice === "never" || now < memory.nextAskAt) return null;
  const needsHelp = context.locales.filter(
    (locale) => locale.status !== "source" && locale.reviewed < locale.total,
  );
  const selected = canonical(context.selectedLocale);
  const direct = needsHelp.find((locale) => locale.locale === selected);
  if (direct) return direct.locale;
  for (const preference of context.preferredLocales) {
    const hint = canonical(preference);
    const exact = needsHelp.find((locale) => locale.locale === hint);
    if (exact) return exact.locale;
    // A generic "fr" can suggest France or Canada; an explicit fr-CA must not become fr-FR.
    if (hint && !hint.includes("-")) {
      const language = needsHelp.find((locale) => locale.locale.split("-")[0] === hint);
      if (language) return language.locale;
    }
  }
  return null;
}
