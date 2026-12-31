<script lang="ts">
  import { onMount } from "svelte";
  import type { LibraryView } from "../api/types.gen";
  import { getLibrary } from "../library";
  import { m } from "../paraglide/messages.js";
  import EmbargoDefaults from "./EmbargoDefaults.svelte";
  import EmbargoSetting from "./EmbargoSetting.svelte";
  import Button from "./Button.svelte";

  let enabled = $state<boolean | null>(null),
    loading = $state(true),
    saving = $state(false);
  let policy = $state<LibraryView["embargo_policy"]>(null);
  function apply(view: LibraryView) {
    policy = view.embargo_policy;
    enabled = view.status === "ready" ? view.quarantine_enabled : null;
  }
  async function load() {
    loading = true;
    try {
      apply(await getLibrary());
    } catch {
      enabled = null;
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    void load();
  });
</script>

<section aria-labelledby="family-library-heading">
  <h3 id="family-library-heading">{m.nav_library()}</h3>
  {#if loading}<p role="status">{m.library_embargo_loading()}</p>
  {:else if enabled === null}
    <p role="alert">{m.library_embargo_load_failed()}</p>
    <Button label={m.library_retry()} onclick={() => void load()} />
  {:else}
    <EmbargoSetting
      {enabled}
      disabled={saving}
      onrefresh={apply}
      onbusy={(value) => (saving = value)}
    />
    {#if policy}
      {#key JSON.stringify(policy)}<EmbargoDefaults
          {policy}
          disabled={saving}
          onrefresh={apply}
          onbusy={(value) => (saving = value)}
        />{/key}
    {/if}
    {#if !saving}<a href="/library?view=embargo">{m.library_embargo_review_link()}</a>{/if}
  {/if}
</section>

<style>
  section {
    display: grid;
    justify-items: start;
    gap: 0.5rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-weight: 650;
  }
  a {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    color: var(--accent-kit);
    text-decoration: underline;
  }
</style>
