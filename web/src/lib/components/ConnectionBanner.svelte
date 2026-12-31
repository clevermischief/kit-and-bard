<script lang="ts">
  import { go } from "../navigation";
  import ReconnectButton from "./ReconnectButton.svelte";
  import type { ConnectionMonitor } from "../connection-monitor.svelte";
  import { hideable } from "../connection";
  import { NOTICE_ICONS, noticeBody, noticeTitle } from "../connection-text";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import Button from "./Button.svelte";

  // One banner at the top of every main page. details: the Status page exists here.
  let { monitor, details }: { monitor: ConnectionMonitor; details: boolean } = $props();

  const shown = $derived(monitor.banner);
  const busy = $derived(shown?.kind === "checking" || shown?.kind === "restarting");
  const canRetry = $derived(shown?.kind === "away" || shown?.kind === "phone_network");
  const checked = $derived(
    details && shown?.track === "server" && shown.kind !== "checking" && shown.kind !== "sign_in",
  );
</script>

{#if shown}
  <div class="banner {shown.tone}" role={shown.tone === "error" ? "alert" : "status"}>
    {#if busy}<span class="spinner" aria-hidden="true"></span>{:else}<Icon
        name={NOTICE_ICONS[shown.kind]}
        size="1.3rem"
      />{/if}
    <div class="text">
      <strong>{noticeTitle(shown)}</strong>
      <span>{noticeBody(shown, monitor.away, monitor.phone.link)}</span>
      {#if canRetry || shown.kind === "sign_in" || checked}
        <div class="actions">
          {#if canRetry}<Button
              icon="refresh"
              label={m.conn_try_again()}
              pending={monitor.retrying}
              onclick={() => void monitor.retry()}
            />{/if}
          {#if shown.kind === "sign_in"}<ReconnectButton grant={shown.grant} />{/if}
          {#if checked}<Button
              variant="quiet"
              label={m.conn_details()}
              onclick={() => {
                go("/settings/status");
              }}
            />{/if}
        </div>
      {/if}
    </div>
    {#if hideable(shown)}<Button
        variant="quiet"
        icon="close"
        iconOnly
        label={m.conn_hide()}
        onclick={() => monitor.dismiss()}
      />{/if}
  </div>
{:else if monitor.recovered}
  <div class="banner ok" role="status">
    <Icon name="check" size="1.3rem" />
    <div class="text"><strong>{m.conn_recovered_title()}</strong></div>
  </div>
{/if}

<style>
  /* Colour, icon and words together: the tone is never colour alone. */
  .banner {
    --tone: var(--accent-kit);
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 0.7rem;
    align-items: start;
    margin-bottom: 1rem;
    padding: 0.8rem 0.9rem;
    border: 1px solid color-mix(in srgb, var(--tone) 38%, var(--border-subtle));
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--tone) 10%, var(--bg-surface));
  }
  .banner > :global(svg) {
    color: var(--tone);
    margin-top: 0.15rem;
  }
  .ok {
    --tone: var(--status-ok);
  }
  .warn {
    --tone: var(--status-warn);
  }
  .error {
    --tone: var(--status-error);
  }
  .text {
    display: grid;
    gap: 0.2rem;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  strong {
    font-weight: 650;
  }
  .text > span {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-top: 0.4rem;
  }
  /* The accent is too light for words on a tinted banner, so the link keeps the text colour. */
  .actions :global(.kb-button.quiet) {
    padding-inline: 0.25rem;
    color: var(--text-primary);
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
  .banner > :global(.kb-button.icon-only) {
    margin: -0.4rem -0.4rem 0 0;
  }
  .spinner {
    width: 1.15rem;
    height: 1.15rem;
    margin-top: 0.15rem;
    border: 2.5px solid color-mix(in srgb, var(--tone) 30%, transparent);
    border-top-color: var(--tone);
    border-radius: 50%;
  }
  @media (prefers-reduced-motion: no-preference) {
    .spinner {
      animation: spin 1s linear infinite;
    }
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
