<script lang="ts">
  // How far a connected service is with a title's files: how many titles come first, or
  // how much has arrived. It changes every few seconds, so it is not read aloud each time.
  import type { BuilderCopyProgress } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { mediaSize } from "../studio-media";

  let { progress }: { progress: BuilderCopyProgress } = $props();
  // The whole size may be rounded, so what has arrived can pass it.
  const received = $derived(
    progress.total ? Math.min(progress.received, progress.total) : progress.received,
  );
</script>

<div aria-live="off">
  {#if progress.state === "downloading"}
    {#if progress.total}
      <progress max={progress.total} value={received} aria-label={m.copy_downloading_label()}
      ></progress>
      <p>
        {m.copy_downloading_of({ done: mediaSize(received), total: mediaSize(progress.total) })}
      </p>
    {:else}<p>{m.copy_downloading({ done: mediaSize(received) })}</p>{/if}
  {:else if progress.ahead === 0}<p>{m.copy_queue_next()}</p>
  {:else if progress.ahead === 1}<p>{m.copy_queue_one()}</p>
  {:else}<p>{m.copy_queue_many({ count: String(progress.ahead) })}</p>{/if}
</div>

<style>
  div {
    display: grid;
    gap: 0.25rem;
    padding-block: 0.35rem;
    font-variant-numeric: tabular-nums;
  }
  progress {
    width: 100%;
    height: 0.5rem;
    accent-color: var(--accent-kit);
  }
</style>
