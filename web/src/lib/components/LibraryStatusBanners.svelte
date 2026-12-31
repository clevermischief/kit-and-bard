<script lang="ts">
  import type { CardStreamHealth, ContentIndex, LibraryAddition } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import LibraryAdditions from "./LibraryAdditions.svelte";
  import LibraryStreamHealth from "./LibraryStreamHealth.svelte";
  import Notice from "./Notice.svelte";
  import Button from "./Button.svelte";

  let {
    additions,
    quarantined,
    contents,
    indexFailed,
    listenersFailed,
    annotationFailed,
    onhealth,
    onretrylisteners,
    onretryannotations,
  }: {
    additions: LibraryAddition[];
    quarantined: boolean;
    contents: ContentIndex | null;
    indexFailed: boolean;
    listenersFailed: boolean;
    annotationFailed: boolean;
    onhealth: (value: ReadonlyMap<string, CardStreamHealth>) => void;
    onretrylisteners: () => void;
    onretryannotations: () => void;
  } = $props();
</script>

<LibraryAdditions {additions} />
<LibraryStreamHealth {onhealth} />
{#if !quarantined}
  {#if indexFailed}<p class="date-help" role="status">{m.library_contents_failed()}</p>
  {:else if contents && contents.indexed_cards < contents.total_cards}<p
      class="date-help"
      role="status"
    >
      {m.library_contents_progress({
        done: String(contents.indexed_cards),
        total: String(contents.total_cards),
      })}
    </p>{/if}
  {#if contents?.truncated}<p class="date-help" role="status">
      {m.library_contents_limited()}
    </p>{/if}
  {#if listenersFailed}<Notice tone="warn">
      {m.library_listeners_failed()}
      <Button variant="quiet" label={m.library_retry()} onclick={onretrylisteners} />
    </Notice>{/if}
  {#if annotationFailed}<Notice tone="error">
      {m.library_organization_failed()}
      <Button variant="quiet" label={m.library_retry()} onclick={onretryannotations} />
    </Notice>{/if}
{/if}

<style>
  .date-help {
    font-size: 0.8rem;
    color: var(--text-secondary);
    margin-block: 0.3rem 0.5rem;
  }
</style>
