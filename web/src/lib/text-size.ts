// Text size: a choice kept in this browser only. Sizes across the app are in rem, so
// one attribute on the root element scales words, buttons and spacing together (app.css).

export const TEXT_SIZES = ["standard", "large", "larger"] as const;
export type TextSize = (typeof TEXT_SIZES)[number];

export const TEXT_SIZE_KEY = "kb-text-size";

export function parseTextSize(value: unknown): TextSize {
  return TEXT_SIZES.find((size) => size === value) ?? "standard";
}

/** Sets data-text on the root element; "standard" removes it. */
export function applyTextSize(root: { dataset: DOMStringMap }, size: TextSize): void {
  if (size === "standard") {
    delete root.dataset["text"];
    return;
  }
  root.dataset["text"] = size;
}

// Storage can be missing or throw (private windows, blocked site data); the size then simply
// isn't remembered.

export function loadTextSize(storage: Pick<Storage, "getItem"> | undefined): TextSize {
  try {
    return parseTextSize(storage?.getItem(TEXT_SIZE_KEY));
  } catch {
    return "standard";
  }
}

export function saveTextSize(
  storage: Pick<Storage, "setItem" | "removeItem"> | undefined,
  size: TextSize,
): void {
  try {
    if (size === "standard") storage?.removeItem(TEXT_SIZE_KEY);
    else storage?.setItem(TEXT_SIZE_KEY, size);
  } catch {
    // Not remembered; the choice still applies to this page.
  }
}

/** Applies and remembers a text size in one step. */
export function chooseTextSize(doc: Document, storage: Storage | undefined, size: TextSize): void {
  applyTextSize(doc.documentElement, size);
  saveTextSize(storage, size);
}
