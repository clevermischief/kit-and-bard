<script lang="ts">
  // How listening reports stand for one connected service, shown in Studio where a title is
  // copied: on or off, and a button to the same settings as Settings > Connected
  // services. Nothing is asked here; reports follow Activity's Who listened.
  import { onMount } from "svelte";
  import type { ServiceConnection } from "../api/types.gen";
  import { getReports } from "../connected-services";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import ServiceReportsSheet from "./ServiceReportsSheet.svelte";

  let { service }: { service: ServiceConnection } = $props();
  let enabled = $state<boolean | null>(null),
    open = $state(false);
  let live = true;

  async function load() {
    try {
      const view = await getReports(service.id);
      if (live) enabled = view.settings.enabled;
    } catch {
      if (live) enabled = null;
    }
  }
  onMount(() => {
    void load();
    return () => {
      live = false;
    };
  });
</script>

<div class="line">
  {#if enabled !== null}<p class="meta">
      {enabled
        ? m.reports_line_on({ name: service.name })
        : m.reports_line_off({ name: service.name })}
    </p>{/if}
  <Button
    variant="quiet"
    icon="history"
    label={m.services_reports()}
    onclick={() => (open = true)}
  />
</div>
{#if open}<ServiceReportsSheet
    {service}
    onclose={() => {
      open = false;
      void load();
    }}
  />{/if}

<style>
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.25rem 0.6rem;
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
