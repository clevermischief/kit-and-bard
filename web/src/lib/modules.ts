export type Module = "players" | "studio";

export function parseModules(value: unknown): Module[] {
  if (value === undefined || value === null) return ["players", "studio"];
  if (!Array.isArray(value) || value.length < 1 || value.length > 2) return [];
  const result: Module[] = [];
  for (const entry of value as unknown[]) {
    if ((entry !== "players" && entry !== "studio") || result.includes(entry)) return [];
    result.push(entry);
  }
  return result;
}
