<script lang="ts">
  // Phone push notifications for the device in hand, with their limits stated plainly.
  // The saved channel then appears in the list like any other and is edited there.
  import { onMount } from "svelte";
  import type { Channel } from "../api/types.gen";
  import { STARTING_EVENTS } from "../notifications";
  import {
    PushDenied,
    block,
    environment,
    ownChannel,
    turnOff,
    turnOn,
    type PushBlock,
  } from "../push";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    serverKey,
    channels,
    onadded,
    onremoved,
    compact = false,
  }: {
    serverKey: string;
    channels: Channel[];
    onadded: (channel: Channel) => void;
    onremoved: (id: number) => void;
    compact?: boolean;
  } = $props();
  let blocked = $state<PushBlock>("unsupported");
  let mine = $state<Channel | null>(null);
  let checked = $state(false);
  let name = $state(m.push_default_name());
  let busy = $state(false),
    error = $state("");
  const reasons: Record<Exclude<PushBlock, "">, () => string> = {
    no_https: m.push_block_no_https,
    install_first: m.push_block_install_first,
    unsupported: m.push_block_unsupported,
    blocked: m.push_block_blocked,
  };

  async function refresh() {
    blocked = block(environment(), serverKey);
    try {
      mine = blocked === "" ? await ownChannel(channels) : null;
    } catch {
      mine = null;
    }
    checked = true;
  }

  onMount(() => {
    void refresh();
  });

  async function enable(submit: SubmitEvent) {
    submit.preventDefault();
    if (busy) return;
    busy = true;
    error = "";
    try {
      mine = await turnOn(serverKey, name.trim() || m.push_default_name(), [...STARTING_EVENTS]);
      onadded(mine);
    } catch (failure) {
      if (failure instanceof PushDenied)
        blocked = environment().permission === "denied" ? "blocked" : "";
      error = failure instanceof PushDenied ? "denied" : "failed";
    } finally {
      busy = false;
    }
  }

  async function disable() {
    if (busy) return;
    busy = true;
    error = "";
    const id = mine?.id;
    try {
      await turnOff(mine);
      mine = null;
      if (id !== undefined) onremoved(id);
    } catch {
      error = "failed";
    } finally {
      busy = false;
    }
  }
</script>

<section class="device" aria-labelledby="push-heading">
  <h4 id="push-heading">{m.push_heading()}</h4>
  {#if !checked}<p class="hint" role="status">{m.push_checking()}</p>
  {:else if blocked}<p class="hint">{reasons[blocked]()}</p>
  {:else if mine}
    <p class="on">{m.push_on({ name: mine.name })}</p>
    <Button label={m.push_turn_off()} pending={busy} onclick={() => void disable()} />
  {:else}
    <form class="grid" onsubmit={enable}>
      <label>
        {m.push_name_label()}<input bind:value={name} maxlength="60" autocomplete="off" />
      </label>
      <Button type="submit" variant="primary" icon="bell" label={m.push_turn_on()} pending={busy} />
    </form>
  {/if}
  {#if error === "denied"}<p role="alert">{m.push_denied()}</p>{:else if error}<p role="alert">
      {m.push_failed()}
    </p>{/if}
  {#if !compact || !blocked}<p class="hint">{m.push_limits()}</p>{/if}
</section>

<style>
  .device {
    display: grid;
    gap: 0.6rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  h4 {
    font-weight: 650;
  }
  .grid {
    display: grid;
    gap: 0.6rem;
  }
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
  }
  input {
    min-height: var(--hit-target);
    width: 100%;
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0 0.6rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .on {
    font-weight: 600;
    color: var(--status-ok);
  }
  .device :global(.kb-button) {
    justify-self: start;
  }
</style>
