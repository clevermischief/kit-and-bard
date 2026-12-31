// Carry only reviewed membership IDs across document loads in this tab.
// The caller rechecks them against the current eligible library.
export function scanSelection(cards: readonly { id: string }[]): string[] {
  const state: unknown = history.state;
  if (
    !state ||
    typeof state !== "object" ||
    !("scanSelection" in state) ||
    !Array.isArray(state.scanSelection)
  )
    return [];
  const eligible = new Set(cards.map((card) => card.id));
  return [
    ...new Set(
      state.scanSelection.filter((id): id is string => typeof id === "string" && eligible.has(id)),
    ),
  ].slice(0, 500);
}

export function openSweep(selected: ReadonlySet<string>) {
  history.replaceState({ ...history.state, scanSelection: [...selected] }, "");
  history.pushState({ scanSelection: [...selected] }, "", "/scan-cards");
  location.reload();
}

export function returnToLibrary(ids: string[]) {
  history.replaceState({ scanSelection: ids }, "", "/library");
  location.reload();
}
