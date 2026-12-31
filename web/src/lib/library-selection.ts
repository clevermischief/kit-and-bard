export function selectionRange(
  ids: string[],
  anchor: string,
  target: string,
  previous: ReadonlySet<string>,
): Set<string> {
  const first = ids.indexOf(anchor),
    last = ids.indexOf(target),
    result = new Set(previous);
  if (first < 0 || last < 0) return result;
  for (
    let index = Math.min(first, last);
    index <= Math.max(first, last) && result.size < 500;
    index++
  ) {
    const id = ids[index];
    if (id) result.add(id);
  }
  return result;
}
export function toggleSelection(previous: ReadonlySet<string>, id: string): Set<string> {
  const next = new Set(previous);
  if (next.has(id)) next.delete(id);
  else if (next.size < 500) next.add(id);
  return next;
}
