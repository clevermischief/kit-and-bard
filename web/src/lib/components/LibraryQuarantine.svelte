<script lang="ts">
  import { tick, untrack } from "svelte";
  import { SvelteMap, SvelteSet } from "svelte/reactivity";
  import type { GiftRef, LibraryView, QuarantinedCard } from "../api/types.gen";
  import { changeQuarantine, getGiftTitle, getLibrary } from "../library";
  import { getLocale } from "../paraglide/runtime.js";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import CardEmbargoEditor from "./CardEmbargoEditor.svelte";
  import EmbargoSetting from "./EmbargoSetting.svelte";
  import Icon from "./Icon.svelte";

  let {
    report,
    disabled,
    onbusy,
    onrefresh,
  }: {
    report: LibraryView;
    disabled: boolean;
    onbusy: (busy: boolean) => void;
    onrefresh: (report: LibraryView) => void;
  } = $props();
  let pending = $state(false),
    failed = $state(false),
    feedback = $state("");
  let limit = $state(50);
  let heading: HTMLHeadingElement;
  const titles = new SvelteMap<string, string>();
  const selected = new SvelteSet<string>();
  const key = (gift: GiftRef) => JSON.stringify([gift.id, gift.first_seen]);
  const time = (entry: QuarantinedCard) => entry.added_at ?? entry.gift.first_seen;
  let entries = $derived([...(report.quarantined ?? [])].sort((a, b) => time(b) - time(a)));
  let picked = $derived(
    entries.filter((entry) => selected.has(key(entry.gift))).map((entry) => entry.gift),
  );
  let locked = $derived(disabled || pending);
  const dates = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });

  // A playback or another browser can release a card while the review is open.
  $effect(() => {
    const remaining = new Set(entries.map((entry) => key(entry.gift)));
    untrack(() => {
      for (const id of selected) if (!remaining.has(id)) selected.delete(id);
      for (const id of titles.keys()) if (!remaining.has(id)) titles.delete(id);
    });
  });

  function dateLabel(entry: QuarantinedCard) {
    if (entry.added_at !== null)
      return m.library_quarantine_added_on({ date: dates.format(entry.added_at) });
    if (entry.gift.first_seen)
      return m.library_quarantine_seen_on({ date: dates.format(entry.gift.first_seen) });
    return m.library_quarantine_date_unknown();
  }
  function toggle(gift: GiftRef) {
    if (!selected.delete(key(gift))) selected.add(key(gift));
  }
  function selectAll(checked: boolean) {
    selected.clear();
    if (checked) for (const entry of entries) selected.add(key(entry.gift));
  }
  function begin() {
    pending = true;
    onbusy(true);
    failed = false;
    feedback = "";
  }
  function end() {
    pending = false;
    onbusy(false);
  }
  async function release(gifts: GiftRef[]) {
    if (locked || !gifts.length) return;
    begin();
    let latest: LibraryView | undefined;
    let done = 0;
    const opener = document.activeElement;
    try {
      // Freeze the chosen memberships, including cards beyond the displayed page.
      while (done < gifts.length) {
        const batch = gifts.slice(done, done + 500);
        latest = await changeQuarantine({ enabled: null, release: batch });
        done += batch.length;
      }
    } catch {
      failed = true;
      // A stale membership or a lost response can leave fewer holds than expected.
      try {
        latest = await getLibrary();
      } catch {
        /* Keep the last confirmed batch. */
      }
    } finally {
      if (latest) onrefresh(latest);
      if (done) feedback = m.library_quarantine_released({ count: String(done) });
      end();
    }
    await tick();
    if (opener && !opener.isConnected && document.activeElement === document.body) heading?.focus();
  }
  async function reveal(gift: GiftRef) {
    const id = key(gift);
    if (titles.delete(id)) return;
    begin();
    try {
      titles.set(id, await getGiftTitle(gift));
    } catch {
      failed = true;
    } finally {
      end();
    }
  }
</script>

<section class="review" aria-labelledby="quarantine-heading">
  <header>
    <div>
      <h2 id="quarantine-heading" tabindex="-1" bind:this={heading}>
        {m.library_quarantine_review()}
      </h2>
      <p>{m.library_quarantine_help()}</p>
    </div>
    <EmbargoSetting
      enabled={report.quarantine_enabled}
      disabled={locked}
      {onrefresh}
      onbusy={(value) => {
        if (value) begin();
        else end();
      }}
    />
  </header>
  {#if entries.length}
    <div class="toolbar">
      <label>
        <input
          type="checkbox"
          checked={picked.length === entries.length}
          indeterminate={picked.length > 0 && picked.length < entries.length}
          disabled={locked}
          onchange={(event) => selectAll(event.currentTarget.checked)}
        />
        {m.library_quarantine_select_all({ count: String(entries.length) })}
      </label>
      {#if picked.length}
        <Button
          variant="primary"
          disabled={locked}
          label={m.library_quarantine_release_selected({ count: String(picked.length) })}
          onclick={() => void release(picked)}
        />
      {/if}
    </div>
  {/if}
  {#if failed}<p role="alert">{m.library_quarantine_failed()}</p>{/if}
  <p role="status">{feedback}</p>
  {#if entries.length}
    <ul>
      {#each entries.slice(0, limit) as entry, index (key(entry.gift))}
        {@const id = key(entry.gift)}
        <li class:chosen={selected.has(id)}>
          <label class="identity">
            <input
              type="checkbox"
              checked={selected.has(id)}
              disabled={locked}
              onchange={() => toggle(entry.gift)}
            />
            <span class="back" aria-hidden="true"><Icon name="gift" /></span>
            <span class="caption">
              <strong>
                {titles.get(id) ?? m.library_quarantine_hidden({ number: String(index + 1) })}
              </strong>
              <small>{dateLabel(entry)}</small>
              <small>
                {entry.reveal_at === -1
                  ? m.embargo_manual()
                  : entry.reveal_at > 0
                    ? m.embargo_due({ date: dates.format(entry.reveal_at) })
                    : m.embargo_play()}
              </small>
            </span>
          </label>
          <div class="actions">
            <Button
              variant="quiet"
              label={titles.get(id)
                ? m.library_quarantine_hide_title()
                : m.library_quarantine_reveal()}
              disabled={locked}
              onclick={() => void reveal(entry.gift)}
            />
            <CardEmbargoEditor
              gift={entry.gift}
              enabled={report.quarantine_enabled}
              expected={entry.reveal_at}
              initialDate={entry.reveal_date ?? ""}
              disabled={locked}
              {onrefresh}
              onbusy={(value) => {
                if (value) begin();
                else end();
              }}
            />
            <Button
              label={m.library_quarantine_release()}
              disabled={locked}
              onclick={() => void release([entry.gift])}
            />
          </div>
        </li>
      {/each}
    </ul>
    {#if entries.length > limit}<Button
        label={m.library_quarantine_more()}
        onclick={() => (limit += 50)}
      />{/if}
  {:else}<p>{m.library_quarantine_empty()}</p>{/if}
</section>

<style>
  .review {
    display: grid;
    gap: 0.75rem;
    margin-block: 1.25rem;
  }
  header,
  .toolbar,
  li,
  .actions,
  label {
    display: flex;
    align-items: center;
    gap: 0.65rem;
  }
  header,
  .toolbar,
  li {
    justify-content: space-between;
    flex-wrap: wrap;
  }
  h2 {
    margin: 0;
    font: 700 1.25rem var(--font-heading);
  }
  header p,
  small {
    color: var(--text-secondary);
  }
  header p {
    margin-top: 0.25rem;
  }
  label {
    cursor: pointer;
    min-height: var(--hit-target);
  }
  input {
    width: 1.1rem;
    height: 1.1rem;
    flex-shrink: 0;
    accent-color: var(--accent-kit);
  }
  .toolbar {
    min-height: var(--hit-target);
    border-top: 1px solid var(--border-subtle);
    padding-top: 0.5rem;
  }
  ul {
    list-style: none;
    padding: 0;
    margin: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    overflow: hidden;
  }
  li {
    background: var(--bg-surface);
    padding: 0.6rem 0.85rem;
  }
  li + li {
    border-top: 1px solid var(--border-subtle);
  }
  .chosen {
    background: color-mix(in srgb, var(--accent-kit) 9%, var(--bg-surface));
  }
  .identity {
    min-width: 0;
    flex: 1 1 13rem;
  }
  .caption {
    display: grid;
    gap: 0.2rem;
    overflow-wrap: anywhere;
  }
  .back {
    flex: none;
    display: grid;
    place-items: center;
    width: 2.1rem;
    height: 2.85rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    color: var(--brand-bard);
  }
  .actions {
    flex-wrap: wrap;
  }
  small {
    font-size: 0.85rem;
  }
  [role="status"]:empty {
    display: none;
  }
  @media (max-width: 639px) {
    .actions {
      margin-inline-start: auto;
    }
  }
</style>
