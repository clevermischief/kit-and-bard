export interface ScanRow {
  key: number;
  fingerprint: string;
  crop: string;
  title: string;
  author: string;
  cardID: string;
  suggestion: string;
  quantity: number;
  product: string;
  alternatives: string[];
}

export function shopLink(region: string, title: string, author: string, includeAuthor: boolean) {
  if (!["eu", "uk", "us"].includes(region)) return "";
  const term = [title.trim(), includeAuthor || !title.trim() ? author.trim() : ""]
    .filter(Boolean)
    .join(" ");
  if (!term) return "";
  const url = new URL("/collections/library", "https://" + region + ".yotoplay.com");
  url.searchParams.set("q", term);
  return url.href;
}

// Keep a compact dismissal key after releasing the cropped photograph.
export function cropKey(image: string): string {
  let first = 2166136261,
    second = 5381;
  for (let i = 0; i < image.length; i++) {
    first = Math.imul(first ^ image.charCodeAt(i), 16777619);
    second = Math.imul(second, 33) ^ image.charCodeAt(i);
  }
  return [image.length, first, second].join("-");
}

// Copy only the canonical public product page. Discard tracking, query and fragment data.
export function productLink(input: string): string {
  try {
    const url = new URL(input);
    if (url.protocol !== "https:" || url.username || url.password || url.port) return "";
    if (!["eu.yotoplay.com", "uk.yotoplay.com", "us.yotoplay.com"].includes(url.hostname))
      return "";
    return /^\/products\/[a-z0-9][a-z0-9-]*\/?$/.test(url.pathname)
      ? url.origin + url.pathname
      : "";
  } catch {
    return "";
  }
}

export function saleText(rows: ScanRow[], untitled: string) {
  return rows
    .map((r) =>
      [r.quantity + " × " + (r.title.trim() || untitled), r.author.trim(), productLink(r.product)]
        .filter(Boolean)
        .join(" · "),
    )
    .join("\n");
}
