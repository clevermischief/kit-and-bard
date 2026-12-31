<script lang="ts">
  import { dateTime } from "../time-format";
  import { onMount } from "svelte";
  // Household alerts: channels with their last delivery result, a test button each,
  // and the battery reminder and quiet-hours schedule. Loaded when first opened.
  import type { Channel, Notifications } from "../api/types.gen";
  import { getNotifications, testChannel } from "../notifications";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import NotificationChannelEditor from "./NotificationChannelEditor.svelte";
  import NotificationSchedule from "./NotificationSchedule.svelte";
  import PushThisDevice from "./PushThisDevice.svelte";

  let { available = true, expanded = false }: { available?: boolean; expanded?: boolean } =
    $props();
  let open = $state(false);
  // A Settings page that holds only a few panels opens them; the toggle then loads them.
  onMount(() => {
    if (expanded) open = true;
  });
  let view = $state<Notifications | null>(null);
  let busy = $state(false),
    failed = $state(false);
  let editing = $state<Channel | "new" | null>(null);
  let testing = $state<number | null>(null);
  const dates = dateTime({ dateStyle: "medium", timeStyle: "short" });
  const kinds: Record<string, () => string> = {
    ntfy: m.notify_kind_ntfy,
    webhook: m.notify_kind_webhook,
    apprise: m.notify_kind_apprise,
    webpush: m.push_kind,
  };
  const reasons: Record<string, () => string> = {
    unreachable: m.notify_reason_unreachable,
    timeout: m.notify_reason_timeout,
    rejected: m.notify_reason_rejected,
    server_error: m.notify_reason_server_error,
    http_429: m.notify_reason_http_429,
    invalid_channel: m.notify_reason_invalid_channel,
    gone: m.notify_reason_gone,
  };

  async function load() {
    busy = true;
    failed = false;
    try {
      view = await getNotifications();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  function replace(channel: Channel) {
    if (!view) return;
    const known = view.channels.some((item) => item.id === channel.id);
    view.channels = known
      ? view.channels.map((item) => (item.id === channel.id ? channel : item))
      : [...view.channels, channel];
  }

  async function test(channel: Channel) {
    testing = channel.id;
    try {
      replace(await testChannel(channel.id));
    } catch {
      replace({ ...channel, last_status: "unreachable", last_at: Date.now() });
    } finally {
      testing = null;
    }
  }

  function status(channel: Channel): string {
    if (!channel.last_at) return m.notify_status_never();
    const when = dates.format(channel.last_at);
    if (channel.last_status === "sent") return m.notify_status_sent({ when });
    return m.notify_status_failed({
      when,
      reason: (reasons[channel.last_status] ?? m.notify_reason_unreachable)(),
    });
  }
</script>

<details
  bind:open
  ontoggle={(event) => {
    if (available && event.currentTarget.open && !view && !busy) void load();
  }}
  class="rounded-xl border border-border bg-surface px-4"
>
  <summary class="min-h-11 cursor-pointer py-3 text-sm font-semibold">{m.notify_heading()}</summary>
  {#if open && !available}<p class="mb-4 text-sm text-muted">{m.settings_connect_players()}</p>
  {:else if open}
    <div class="panel">
      <p class="hint">{m.notify_help()}</p>
      {#if busy && !view}<p role="status">{m.notify_loading()}</p>{/if}
      {#if failed}<p role="alert">{m.notify_failed()}</p>
        <Button label={m.notify_reload()} onclick={() => void load()} />{/if}
      {#if view}
        <PushThisDevice
          serverKey={view.push_key}
          channels={view.channels}
          onadded={replace}
          onremoved={(id) => {
            if (view) view.channels = view.channels.filter((item) => item.id !== id);
          }}
        />
        <h4>{m.notify_channels()}</h4>
        {#if view.channels.length === 0 && editing === null}<p class="hint">
            {m.notify_no_channels()}
          </p>{/if}
        <ul class="channels">
          {#each view.channels as channel (channel.id)}
            <li>
              {#if editing !== "new" && editing?.id === channel.id}
                <NotificationChannelEditor
                  {channel}
                  onsaved={(saved) => {
                    replace(saved);
                    editing = null;
                  }}
                  ondeleted={(id) => {
                    if (view) view.channels = view.channels.filter((item) => item.id !== id);
                    editing = null;
                  }}
                  oncancel={() => (editing = null)}
                />
              {:else}
                <div class="channel" class:off={!channel.enabled}>
                  <div class="summary">
                    <strong>{channel.name}</strong>
                    <span class="meta">
                      {kinds[channel.kind]?.()} · {channel.host}{#if !channel.enabled}
                        · {m.notify_off()}{/if}
                    </span>
                    <span
                      class="status"
                      class:problem={channel.last_at > 0 && channel.last_status !== "sent"}
                    >
                      {status(channel)}
                    </span>
                  </div>
                  <div class="actions">
                    <Button
                      label={m.notify_test()}
                      icon="bell"
                      pending={testing === channel.id}
                      disabled={testing !== null}
                      onclick={() => void test(channel)}
                    />
                    <Button
                      label={m.notify_edit()}
                      variant="quiet"
                      onclick={() => (editing = channel)}
                    />
                  </div>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
        {#if editing === "new"}
          <NotificationChannelEditor
            channel={null}
            onsaved={(saved) => {
              replace(saved);
              editing = null;
            }}
            ondeleted={() => (editing = null)}
            oncancel={() => (editing = null)}
          />
        {:else if view.channels.length < 10}
          <Button label={m.notify_add()} icon="plus" onclick={() => (editing = "new")} />
        {/if}
        <NotificationSchedule
          settings={view.settings}
          onsaved={(settings) => {
            if (view) view.settings = settings;
          }}
        />
      {/if}
    </div>
  {/if}
</details>

<style>
  .panel {
    display: grid;
    gap: 0.85rem;
    margin: 0.75rem 0 1rem;
  }
  h4 {
    font-weight: 650;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .channels {
    display: grid;
    gap: 0.6rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .channel {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  .channel.off {
    opacity: 0.7;
  }
  .summary {
    display: grid;
    gap: 0.15rem;
    min-width: 0;
  }
  .meta,
  .status {
    color: var(--text-secondary);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .status.problem {
    color: var(--status-error);
  }
  .actions {
    display: flex;
    gap: 0.4rem;
  }
</style>
