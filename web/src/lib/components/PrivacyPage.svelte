<script lang="ts">
  import { onMount } from "svelte";
  import type { DataSummary, DataSummaryItem } from "../api/types.gen";
  import { formatOldestDate, formatStorageBytes, getDataSummary } from "../data-privacy";
  import { go } from "../navigation";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    players,
    studio = false,
    embedded = false,
  }: {
    players: boolean;
    studio?: boolean;
    embedded?: boolean;
  } = $props();

  let summary = $state<DataSummary | null>(null);

  const byKind = $derived.by(() => {
    const out: Record<string, DataSummaryItem> = {};
    for (const item of summary?.items ?? []) out[item.kind] = item;
    return out;
  });

  function formatMeta(kind: string, includeSize = false): string {
    const item = byKind[kind];
    if (!item) return "";
    const parts = [m.privacy_count_records({ count: String(item.count) })];
    if (item.oldest_at > 0) {
      parts.push(m.privacy_count_oldest({ date: formatOldestDate(item.oldest_at) }));
    }
    if (includeSize && item.bytes > 0) {
      parts.push(m.privacy_count_size({ size: formatStorageBytes(item.bytes) }));
    }
    return parts.join(" · ");
  }

  const studioCount = $derived.by(() => {
    if (!summary) return "";
    const total =
      (byKind["studio_drafts"]?.count ?? 0) +
      (byKind["studio_drawings"]?.count ?? 0) +
      (byKind["studio_covers"]?.count ?? 0) +
      (byKind["studio_services"]?.count ?? 0);
    return m.privacy_count_records({ count: String(total) });
  });

  const libraryMeta = $derived.by(() => {
    if (!summary) return "";
    const cards = byKind["library"]?.count ?? 0;
    const notes = byKind["annotations"]?.count ?? 0;
    return m.privacy_count_records({ count: String(cards + notes) });
  });

  type KeptRow = { id: string; title: string; detail: string; meta: string };

  function buildPlayerRows(): KeptRow[] {
    const historyDays = summary?.history_retention_days || 365;
    const batteryDays = summary?.battery_retention_days || 365;
    return [
      {
        id: "players",
        title: m.privacy_kept_players_title(),
        detail: m.privacy_kept_players_detail(),
        meta: formatMeta("players"),
      },
      {
        id: "history",
        title: m.privacy_kept_history_title(),
        detail: m.privacy_kept_history_detail({ days: String(historyDays) }),
        meta: formatMeta("history"),
      },
      {
        id: "battery",
        title: m.privacy_kept_battery_title(),
        detail:
          summary && !summary.battery_enabled
            ? m.privacy_kept_battery_off()
            : m.privacy_kept_battery_detail({ days: String(batteryDays) }),
        meta: formatMeta("battery"),
      },
      {
        id: "bookmarks",
        title: m.privacy_kept_bookmarks_title(),
        detail: m.privacy_kept_bookmarks_detail(),
        meta: formatMeta("bookmarks"),
      },
      {
        id: "listeners",
        title: m.privacy_kept_listeners_title(),
        detail: m.privacy_kept_listeners_detail(),
        meta: formatMeta("listeners"),
      },
      {
        id: "routines",
        title: m.privacy_kept_routines_title(),
        detail: m.privacy_kept_routines_detail(),
        meta: formatMeta("routines"),
      },
      {
        id: "jukeboxes",
        title: m.privacy_kept_jukeboxes_title(),
        detail: m.privacy_kept_jukeboxes_detail(),
        meta: formatMeta("jukeboxes"),
      },
      {
        id: "alerts",
        title: m.privacy_kept_alerts_title(),
        detail: m.privacy_kept_alerts_detail(),
        meta: formatMeta("alerts"),
      },
      {
        id: "commands",
        title: m.privacy_kept_commands_title(),
        detail: m.privacy_kept_commands_detail(),
        meta: formatMeta("commands"),
      },
    ];
  }

  function buildStudioRows(): KeptRow[] {
    return [
      {
        id: "studio",
        title: m.privacy_kept_studio_title(),
        detail: m.privacy_kept_studio_detail(),
        meta: studioCount,
      },
      {
        id: "studio_media",
        title: m.privacy_kept_studio_media_title(),
        detail:
          summary && !summary.studio_media_enabled
            ? m.privacy_kept_studio_media_off()
            : m.privacy_kept_studio_media_detail(),
        meta: formatMeta("studio_media", true),
      },
    ];
  }

  const rows = $derived.by(() => {
    const list: KeptRow[] = [
      {
        id: "signin",
        title: m.privacy_kept_signin_title(),
        detail: m.privacy_kept_signin_detail(),
        meta: "",
      },
      {
        id: "library",
        title: m.privacy_kept_library_title(),
        detail: m.privacy_kept_library_detail(),
        meta: libraryMeta,
      },
      {
        id: "artwork",
        title: m.privacy_kept_artwork_title(),
        detail: m.privacy_kept_artwork_detail(),
        meta: formatMeta("artwork", true),
      },
    ];
    if (players) list.push(...buildPlayerRows());
    if (studio) list.push(...buildStudioRows());
    list.push({
      id: "browser",
      title: m.privacy_kept_browser_title(),
      detail: m.privacy_kept_browser_detail(),
      meta: "",
    });
    return list;
  });

  onMount(() => {
    const controller = new AbortController();
    void getDataSummary(controller.signal)
      .then((next) => {
        summary = next;
      })
      .catch(() => {
        // Pre-sign-in views may not have API access; policy text still displays in full.
      });
    return () => controller.abort();
  });
</script>

<div class="privacy" class:embedded>
  <section class="card" aria-labelledby="privacy-who">
    <h3 id="privacy-who">{m.privacy_who_heading()}</h3>
    <p>{m.privacy_who_body()}</p>
  </section>

  <section class="card" aria-labelledby="privacy-kept">
    <h3 id="privacy-kept">{m.privacy_kept_heading()}</h3>
    <p class="muted">{m.privacy_kept_intro()}</p>
    <dl class="kept-list">
      {#each rows as row (row.id)}
        <div class="kept-row">
          <dt>{row.title}</dt>
          <dd>
            <p>{row.detail}</p>
            {#if row.meta}<p class="meta">{row.meta}</p>{/if}
          </dd>
        </div>
      {/each}
    </dl>
  </section>

  <section class="card" aria-labelledby="privacy-talks">
    <h3 id="privacy-talks">{m.privacy_talks_heading()}</h3>
    <ul class="plain-list">
      <li>{m.privacy_talks_yoto()}</li>
      {#if players}<li>{m.privacy_talks_alerts()}</li>{/if}
      <li>{m.privacy_talks_streams()}</li>
      {#if studio}<li>{m.privacy_talks_studio()}</li>{/if}
      <li>{m.privacy_talks_checkin()}</li>
    </ul>
  </section>

  <section class="card" aria-labelledby="privacy-children">
    <h3 id="privacy-children">{m.privacy_children_heading()}</h3>
    <p>{m.privacy_children_body()}</p>
  </section>

  <section class="card" aria-labelledby="privacy-yoto">
    <h3 id="privacy-yoto">{m.privacy_yoto_heading()}</h3>
    <p>{m.privacy_yoto_body()}</p>
    <p class="muted">{m.privacy_yoto_revoke_pending()}</p>
  </section>

  {#if !embedded}
    <section class="card" aria-labelledby="privacy-choices">
      <h3 id="privacy-choices">{m.privacy_choices_heading()}</h3>
      <p>{m.privacy_choices_body()}</p>
      <div class="actions">
        <Button
          variant="secondary"
          label={m.privacy_open_server()}
          onclick={() => go("/settings/server")}
        />
        <Button
          variant="secondary"
          label={m.privacy_open_data()}
          onclick={() => go("/settings/data")}
        />
      </div>
    </section>
  {/if}
</div>

<style>
  .privacy {
    display: grid;
    gap: 1rem;
  }
  .card {
    display: grid;
    gap: 0.65rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .embedded .card {
    padding: 0.85rem;
    background: var(--bg-surface-raised);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .kept-list {
    display: grid;
    gap: 0.65rem;
    margin: 0;
  }
  .kept-row {
    display: grid;
    gap: 0.2rem;
    padding-top: 0.65rem;
    border-top: 1px solid var(--border-subtle);
  }
  .kept-row:first-child {
    padding-top: 0;
    border-top: 0;
  }
  dt {
    font-weight: 650;
  }
  dd {
    margin: 0;
    display: grid;
    gap: 0.25rem;
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .meta {
    color: var(--text-primary);
    font-size: var(--font-size-min);
    font-weight: 600;
  }
  .plain-list {
    display: grid;
    gap: 0.45rem;
    margin: 0;
    padding-left: 1.2rem;
    font-size: 0.95rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
    padding-top: 0.25rem;
  }
</style>
