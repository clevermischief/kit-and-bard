import type { BuilderWebIconCheck } from "./api/types.gen";
import { checkStream, playerFormat } from "./builder";
import type { Row } from "./builder-tracks";
import { checkWebIcon, isWebAddress } from "./icon-picker";

export async function verifyStreamRow(
  find: (key: number) => Row | undefined,
  key: number,
  fresh: boolean,
  changed: () => void,
): Promise<void> {
  const row = find(key),
    url = row?.item.stream?.url.trim() ?? "";
  if (!row || !/^https?:\/\/./i.test(url)) return;
  row.checking = true;
  try {
    const check = await checkStream(url, fresh);
    const now = find(key);
    if (!now?.item.stream || now.item.stream.url.trim() !== url) return;
    now.check = check;
    const format = playerFormat(check);
    if (format !== now.item.stream.format) {
      if (format) now.item.stream.format = format;
      else delete now.item.stream.format;
      changed();
    }
  } catch {
    /* the row shows no result; Check again tries once more */
  } finally {
    const now = find(key);
    if (now) now.checking = false;
  }
}

export async function verifyWebIconRow(
  find: (key: number) => Row | undefined,
  key: number,
  fresh: boolean,
): Promise<void> {
  const url = find(key)?.item.web_icon ?? "";
  if (!isWebAddress(url)) return;
  try {
    const check = await checkWebIcon(url, fresh);
    const now = find(key);
    if (now?.item.web_icon === url) now.webCheck = check;
  } catch {
    /* the row shows the address without a preview */
  }
}

export function setRowWebIcon(
  rows: Row[],
  url: string | undefined,
  check: BuilderWebIconCheck | null,
): void {
  for (const row of rows) {
    if (url) row.item.web_icon = url;
    else delete row.item.web_icon;
    row.webCheck = url ? check : null;
  }
}
