/** IDs accepted for a provider lookup, selection or command. */
export function validCardID(value: unknown): value is string {
  return (
    typeof value === "string" &&
    value.length >= 1 &&
    value.length <= 32 &&
    !/[^A-Za-z0-9]/.test(value)
  );
}

export function providerCardID(value: unknown): string {
  if (!validCardID(value)) throw new Error("invalid_response");
  return value;
}

/** Older local favourites and annotations can contain an opaque reference. */
export function savedCardRef(value: unknown): string {
  if (
    typeof value !== "string" ||
    !value.length ||
    value.length > 32 ||
    /[^A-Za-z0-9_-]/.test(value)
  )
    throw new Error("invalid_response");
  return value;
}

export function inspectableCard(id: string, inspectable: boolean): boolean {
  return inspectable && validCardID(savedCardRef(id));
}
