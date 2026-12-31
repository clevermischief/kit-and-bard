// Reading a copied picture with a button, as a phone needs: there is no Ctrl+V there. The
// browser asks the parent first, and allows it only on a secure (https or loopback) address.
import { pictureAddress } from "./pixel-picture";

export function canReadClipboard(): boolean {
  return (
    window.isSecureContext &&
    typeof (navigator.clipboard as Clipboard | undefined)?.read === "function"
  );
}

/** The picture on the clipboard, or a web address copied as text; undefined when it holds neither. */
export async function clipboardPicture(): Promise<Blob | string | undefined> {
  const items = await navigator.clipboard.read();
  for (const item of items) {
    const type = item.types.find((name) => name.startsWith("image/"));
    if (type) return item.getType(type);
  }
  const text = items.find((item) => item.types.includes("text/plain"));
  return text ? pictureAddress(await (await text.getType("text/plain")).text()) : undefined;
}
