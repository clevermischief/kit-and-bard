<script lang="ts">
  // The files of a draft on their way to being cut: one being kept in Studio files
  // says how far it has got, one that failed says why, and the first one kept is looked over.
  import type { FitQueue } from "../builder-fit.svelte";
  import { fitFailure } from "../builder-labels";
  import type { BuilderSession } from "../builder-session.svelte";
  import { m } from "../paraglide/messages.js";
  import BuilderFit from "./BuilderFit.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let { fit, session }: { fit: FitQueue; session: BuilderSession } = $props();
  const now = $derived(fit.current);
</script>

{#each fit.jobs as job (job.key)}
  {#if job.state === "keeping"}
    <Notice>
      <span class="keeping">
        {m.builder_fit_keeping({ name: job.name, percent: Math.round(job.progress * 100) })}
        <progress max="1" value={job.progress} aria-hidden="true"></progress>
        <Button variant="quiet" label={m.builder_cancel()} onclick={() => fit.drop(job.key)} />
      </span>
    </Notice>
  {:else if job.state === "failed"}
    <Notice tone="warn">
      <span class="keeping">
        {m.builder_fit_failed({ name: job.name })}
        {fitFailure(job.error)}
        {#if fit.canRetry(job.key)}<Button
            variant="quiet"
            icon="refresh"
            label={m.builder_retry()}
            onclick={() => fit.retry(job.key)}
          />{/if}
        <Button variant="quiet" label={m.builder_fit_dismiss()} onclick={() => fit.drop(job.key)} />
      </span>
    </Notice>
  {/if}
{/each}
{#if now}
  {#key now.key}
    <BuilderFit job={now} {session} onclose={() => fit.drop(now.key)} />
  {/key}
{/if}

<style>
  .keeping {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.4rem;
    justify-items: start;
    overflow-wrap: anywhere;
  }
  .keeping progress {
    width: 100%;
  }
</style>
