<script lang="ts">
  // A chapter that turned out longer than one track holds offers to be cut, while the
  // page still has the parent's own file to keep in Studio files.
  import { getContext } from "svelte";
  import type { BuilderSession, Row } from "../builder-session.svelte";
  import { FIT, type FitContext } from "../fit-context";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { session, row }: { session: BuilderSession; row: Row } = $props();
  const fit = getContext<FitContext | undefined>(FIT);
  const tooLong = $derived(
    !row.item.copy && (row.item.audio?.duration ?? 0) > session.limits.track_seconds + 1,
  );
  let busy = $state(false);

  async function cut() {
    const own = row.own;
    if (!own || !fit) return;
    busy = true;
    try {
      fit.cut(new File([await own.open()], own.name, { type: own.type }), row.key);
    } finally {
      busy = false;
    }
  }
</script>

{#if tooLong && fit?.offered() && row.own}
  <p class="offer">
    <span>{m.builder_fit_long({ minutes: Math.round(session.limits.track_seconds / 60) })}</span>
    <Button
      variant="quiet"
      icon="sparkle"
      label={m.builder_fit_cut()}
      disabled={busy}
      onclick={() => void cut()}
    />
  </p>
{/if}

<style>
  .offer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem 0.75rem;
    font-size: 0.9rem;
  }
</style>
