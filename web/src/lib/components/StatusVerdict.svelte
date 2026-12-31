<script lang="ts">
  import ReconnectButton from "./ReconnectButton.svelte";
  import type { ConnectionMonitor } from "../connection-monitor.svelte";
  import {
    NOTICE_ICONS,
    noticeBody,
    noticeStillWorks,
    noticeSteps,
    noticeTitle,
  } from "../connection-text";
  import { m } from "../paraglide/messages.js";
  import { momentText } from "../time-format";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  // The Status page's verdict: the banner's own notice, with when it began, steps
  // to try and what still works. It stands in for the banner on this page, so the two agree.
  // waitUntil: the server's manual-check floor; Check now waits for it.
  let {
    monitor,
    now,
    checking,
    waitUntil,
    oncheck,
  }: {
    monitor: ConnectionMonitor;
    now: number;
    checking: boolean;
    waitUntil: number;
    oncheck: () => void;
  } = $props();

  const notice = $derived(monitor.notice);
  const verdict = $derived(monitor.server?.verdict ?? null);
  const busy = $derived(
    notice ? notice.kind === "checking" || notice.kind === "restarting" : !verdict,
  );
  const tone = $derived(notice?.tone ?? (verdict ? "ok" : "info"));
  const steps = $derived(notice ? noticeSteps(notice, monitor.away) : []);
  const works = $derived(notice ? noticeStillWorks(notice) : "");
  const waiting = $derived(!checking && monitor.phone.reach === "ok" && now < waitUntil);
  const meta = $derived.by(() => {
    const parts: string[] = [];
    if (notice && notice.since > 0)
      parts.push(m.status_since({ time: momentText(notice.since, now) }));
    if (notice?.track !== "phone" && verdict) {
      parts.push(
        verdict.checked_at > 0
          ? m.status_checked({ time: momentText(verdict.checked_at, now) })
          : m.track_not_checked(),
      );
    }
    return parts.join(" · ");
  });
</script>

<section class="verdict {tone}" aria-labelledby="verdict-title">
  {#if busy}<span class="spinner" aria-hidden="true"></span>
  {:else}<Icon name={notice ? NOTICE_ICONS[notice.kind] : "check"} size="1.5rem" />{/if}
  <div class="text">
    <h3 id="verdict-title" aria-live="polite">
      {notice ? noticeTitle(notice) : verdict ? m.status_ok_title() : m.conn_chip_checking()}
    </h3>
    <p>{notice ? noticeBody(notice, monitor.away, monitor.phone.link) : m.status_ok_body()}</p>
    {#if meta}<p class="meta">{meta}</p>{/if}
    {#if steps.length > 0}
      <h4>{m.status_steps()}</h4>
      <ol>
        {#each steps as step, i (i)}<li>{step}</li>{/each}
      </ol>
    {/if}
    {#if works}<p class="works">{works}</p>{/if}
    <div class="actions">
      <Button
        icon="refresh"
        label={checking ? m.status_checking() : m.diag_check_now()}
        pending={checking}
        disabled={waiting}
        onclick={oncheck}
      />
      {#if notice?.kind === "sign_in"}<ReconnectButton grant={notice.grant} />{/if}
      {#if waiting}<span class="wait">
          {m.status_check_again({ time: momentText(waitUntil, now) })}
        </span>{/if}
    </div>
  </div>
</section>

<style>
  /* Colour, icon and words together, as on the banner: the tone is never colour alone. */
  .verdict {
    --tone: var(--accent-kit);
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0.8rem;
    align-items: start;
    padding: 1rem;
    border: 1px solid color-mix(in srgb, var(--tone) 38%, var(--border-subtle));
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--tone) 10%, var(--bg-surface));
  }
  .verdict > :global(svg) {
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
    gap: 0.35rem;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.15rem;
    font-weight: 650;
  }
  h4 {
    margin-top: 0.4rem;
    font-weight: 650;
  }
  .meta,
  .works,
  .wait {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  ol {
    display: grid;
    gap: 0.25rem;
    padding-inline-start: 1.3rem;
    list-style: decimal;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
    margin-top: 0.5rem;
  }
  .spinner {
    width: 1.35rem;
    height: 1.35rem;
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
