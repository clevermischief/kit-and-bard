<script lang="ts">
  // The files this server is fetching from web addresses for a draft: each says how
  // much has arrived and can be stopped, and one that failed says why.
  import type { FetchJob, FetchQueue } from "../builder-fetch.svelte";
  import { fetchFailure } from "../builder-labels";
  import { m } from "../paraglide/messages.js";
  import { mediaSize } from "../studio-media";
  import { fetchName, fetchRetryable, fetchStreamable } from "../web-fetch";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let { fetches, onstream }: { fetches: FetchQueue; onstream: (address: string) => void } =
    $props();

  function progress(job: FetchJob): string {
    const name = fetchName(job.name, job.address);
    if (job.state === "waiting") return m.builder_fetch_waiting({ name });
    return job.total > 0
      ? m.builder_fetch_progress({
          name,
          got: mediaSize(job.received),
          total: mediaSize(job.total),
        })
      : m.builder_fetch_progress_some({ name, got: mediaSize(job.received) });
  }
</script>

{#each fetches.jobs as job (job.key)}
  {#if job.state === "failed"}
    <Notice tone="warn">
      <span class="fetching">
        {m.builder_fetch_failed({ name: fetchName(job.name, job.address) })}
        {fetchFailure(job.error)}
        <span class="row">
          {#if fetchStreamable(job.error)}<Button
              variant="quiet"
              icon="stream"
              label={m.builder_address_as_stream()}
              onclick={() => {
                onstream(job.address);
                fetches.drop(job.key);
              }}
            />{:else if fetchRetryable(job.error)}<Button
              variant="quiet"
              icon="refresh"
              label={m.builder_retry()}
              onclick={() => fetches.retry(job.key)}
            />{/if}
          <Button
            variant="quiet"
            label={m.builder_fit_dismiss()}
            onclick={() => fetches.drop(job.key)}
          />
        </span>
      </span>
    </Notice>
  {:else}
    <Notice>
      <span class="fetching" role="status">
        {progress(job)}
        <progress
          max={job.total > 0 ? job.total : 1}
          value={job.total > 0 ? job.received : undefined}
          aria-hidden="true"
        ></progress>
        <Button
          variant="quiet"
          icon="stop"
          label={m.builder_fetch_stop()}
          onclick={() => fetches.drop(job.key)}
        />
      </span>
    </Notice>
  {/if}
{/each}

<style>
  .fetching {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.4rem;
    justify-items: start;
    overflow-wrap: anywhere;
  }
  .fetching progress {
    width: 100%;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
