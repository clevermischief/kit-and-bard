// Theme engine. index.html applies the stored choice before first paint;
// this module reads and changes it at runtime. Keep STORAGE_KEY and the values in sync with the
// inline script in index.html.

export const THEMES = ["system", "light", "dark", "dim"] as const;
export type Theme = (typeof THEMES)[number];

export const STORAGE_KEY = "kb-theme";

export function parseTheme(value: unknown): Theme {
  return THEMES.find((t) => t === value) ?? "system";
}

/** Sets data-theme on the root element; "system" removes it so the OS preference applies. */
export function applyTheme(root: { dataset: DOMStringMap }, theme: Theme): void {
  if (theme === "system") {
    delete root.dataset["theme"];
    return;
  }
  root.dataset["theme"] = theme;
}

// Storage can be missing or throw (private windows, blocked site data); the theme then
// simply isn't remembered.

export function loadTheme(storage: Pick<Storage, "getItem"> | undefined): Theme {
  try {
    return parseTheme(storage?.getItem(STORAGE_KEY));
  } catch {
    return "system";
  }
}

export function saveTheme(
  storage: Pick<Storage, "setItem" | "removeItem"> | undefined,
  theme: Theme,
): void {
  try {
    if (theme === "system") {
      storage?.removeItem(STORAGE_KEY);
    } else {
      storage?.setItem(STORAGE_KEY, theme);
    }
  } catch {
    // Not remembered; the choice still applies to this page.
  }
}

/**
 * Points the browser's theme-color (the phone status and address bar) at the page surface, so
 * Nursery Dim never sits under a bright bar. "system" restores the light/dark pair from index.html.
 */
export function syncThemeColor(doc: Document, theme: Theme): void {
  const surface =
    doc.defaultView
      ?.getComputedStyle(doc.documentElement)
      .getPropertyValue("--bg-surface")
      .trim() ?? "";
  for (const meta of doc.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    meta.dataset["system"] ??= meta.content;
    meta.content = theme === "system" || surface === "" ? meta.dataset["system"] : surface;
  }
}

/** Applies, remembers and paints a theme choice in one step. */
export function chooseTheme(doc: Document, storage: Storage | undefined, theme: Theme): void {
  applyTheme(doc.documentElement, theme);
  saveTheme(storage, theme);
  syncThemeColor(doc, theme);
}
