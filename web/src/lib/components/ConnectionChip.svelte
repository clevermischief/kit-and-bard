<script lang="ts">
  import type { ConnectionMonitor } from "../connection-monitor.svelte";
  import { noticeKey } from "../connection";
  import { noticeTitle } from "../connection-text";
  import { thisDevice } from "../device";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import StatusMark from "./StatusMark.svelte";

  // The quiet header chip: a phone half and a server half, each with its own mark.
  // onopen opens the Status page where it exists; without it the chip only reports.
  let { monitor, onopen }: { monitor: ConnectionMonitor; onopen?: (() => void) | undefined } =
    $props();

  const computer = thisDevice() === "computer";
  const chip = $derived(monitor.chip);
  const hidden = $derived(
    monitor.notice && noticeKey(monitor.notice) === monitor.dismissed ? monitor.notice : null,
  );
  const label = $derived.by(() => {
    if (chip.phone === "error") return computer ? m.conn_chip_computer() : m.conn_chip_phone();
    if (chip.server === "busy") return m.conn_chip_checking();
    if (chip.server === "warn" || chip.server === "error") return m.conn_chip_server();
    if (chip.server === "unknown") return m.conn_chip_unknown();
    return m.conn_chip_ok();
  });
  const tone = $derived(
    chip.phone === "error" || chip.server === "error"
      ? "error"
      : chip.server === "warn"
        ? "warn"
        : "",
  );
</script>

{#snippet halves()}
  <span class="half">
    <Icon name={computer ? "computer" : "phone"} size="1.05rem" /><StatusMark kind={chip.phone} />
  </span>
  <span class="half"><Icon name="server" size="1.05rem" /><StatusMark kind={chip.server} /></span>
  {#if hidden}<span class="named">{noticeTitle(hidden)}</span>{/if}
{/snippet}

{#if onopen}
  <button class="chip {tone}" aria-label={label} title={label} onclick={onopen}>
    {@render halves()}
  </button>
{:else}
  <span class="chip {tone}" role="img" aria-label={label} title={label}>{@render halves()}</span>
{/if}

<style>
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    min-height: var(--hit-target);
    padding: 0 0.6rem;
    border-radius: 999px;
    border: 1px solid var(--border-subtle);
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
    white-space: nowrap;
  }
  .chip.warn {
    border-color: color-mix(in srgb, var(--status-warn) 50%, var(--border-subtle));
    background: color-mix(in srgb, var(--status-warn) 10%, var(--bg-surface));
    color: var(--text-primary);
  }
  .chip.error {
    border-color: color-mix(in srgb, var(--status-error) 50%, var(--border-subtle));
    background: color-mix(in srgb, var(--status-error) 9%, var(--bg-surface));
    color: var(--text-primary);
  }
  .half {
    display: inline-flex;
    align-items: center;
    gap: 0.15rem;
    padding-inline: 0.15rem;
  }
  .half + .half {
    border-inline-start: 1px solid var(--border-subtle);
    padding-inline-start: 0.4rem;
  }
  .named {
    margin-inline-start: 0.35rem;
    font-size: 0.85rem;
    font-weight: 600;
  }
  /* On a phone the header holds the mark, the chip, the theme and Settings on one row. */
  @media (max-width: 639px) {
    .named {
      display: none;
    }
    .chip {
      gap: 0;
      padding: 0 0.35rem;
    }
    .half {
      gap: 0.05rem;
      padding-inline: 0.1rem;
    }
    .half + .half {
      padding-inline-start: 0.25rem;
    }
  }
</style>
