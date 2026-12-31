// Whose listening Stats and In review show: "" for everyone, "player:<id>" or "listener:<id>".
/** One child's figures are worked out from History itself, for up to a month. */
export const LONGEST_LISTENER_DAYS = 31;

export function scopeQuery(scope: string): { player: string; listener: number } {
  if (scope.startsWith("player:")) return { player: scope.slice(7), listener: 0 };
  if (scope.startsWith("listener:")) return { player: "", listener: Number(scope.slice(9)) };
  return { player: "", listener: 0 };
}

export const isListener = (scope: string) => scope.startsWith("listener:");
