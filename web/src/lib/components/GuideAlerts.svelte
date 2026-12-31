<script lang="ts">
  // Setup guide, last step: phone notifications on this device. Other channels and
  // the battery levels are in Settings > Alerts.
  import { onMount } from "svelte";
  import type { Notifications } from "../api/types.gen";
  import { getNotifications } from "../notifications";
  import { m } from "../paraglide/messages.js";
  import PushThisDevice from "./PushThisDevice.svelte";

  let view = $state<Notifications | null>(null);
  let failed = $state(false);

  onMount(() => {
    void getNotifications()
      .then((loaded) => {
        view = loaded;
      })
      .catch(() => {
        failed = true;
      });
  });
</script>

<h3>{m.guide_alerts_title()}</h3>
<p class="hint">{m.guide_alerts_help()}</p>
{#if view}
  <PushThisDevice
    compact
    serverKey={view.push_key}
    channels={view.channels}
    onadded={(channel) => {
      if (view)
        view.channels = [...view.channels.filter((item) => item.id !== channel.id), channel];
    }}
    onremoved={(id) => {
      if (view) view.channels = view.channels.filter((item) => item.id !== id);
    }}
  />
{:else if failed}<p role="alert">{m.guide_alerts_failed()}</p>
{:else}<p role="status" class="hint">{m.push_checking()}</p>{/if}

<style>
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
</style>
