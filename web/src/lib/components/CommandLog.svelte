<script lang="ts">
  // The command log: what was sent to the players, or refused for an API key, and where
  // it came from. Settings shows all of it; a key's and a player's pages show their own.
  import { onMount } from "svelte";
  import type { CommandEntry } from "../api/types.gen";
  import { getCommands, type CommandFilter } from "../command-log";
  import { getLibrary } from "../library";
  import { getLocale } from "../paraglide/runtime.js";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import { actionLabels, viaLabels } from "./key-labels";

  let {
    filter = {},
    cardTitle,
    compact = false,
  }: {
    filter?: CommandFilter;
    cardTitle?: (id: string) => string;
    compact?: boolean;
  } = $props();
  // Card titles from the library when the page has none to hand; an ID until they arrive.
  let titles = $state<Map<string, string>>(new Map());
  const title = (id: string) => cardTitle?.(id) ?? titles.get(id) ?? id;
  let entries = $state<CommandEntry[]>([]);
  let before = $state(0);
  let busy = $state(false),
    failed = $state(false),
    loaded = $state(false);
  const when = new Intl.DateTimeFormat(getLocale(), {
    weekday: "short",
    day: "numeric",
    month: "short",
    hour: "numeric",
    minute: "2-digit",
  });

  onMount(() => {
    void more(true);
    if (!cardTitle)
      void getLibrary()
        .then((library) => {
          titles = new Map(library.cards.map((card) => [card.id, card.title]));
        })
        .catch(() => {
          /* IDs stay */
        });
  });

  async function more(first = false) {
    busy = true;
    failed = false;
    try {
      const page = await getCommands(first ? filter : { ...filter, before });
      entries = first ? page.entries : [...entries, ...page.entries];
      before = page.before;
      loaded = true;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  function source(e: CommandEntry): string {
    const { kind, name } = e.source;
    if (kind === "key") return m.commands_from_key({ name });
    if (kind === "jukebox") return m.commands_from_jukebox({ name });
    if (kind === "routine") return m.commands_from_routine({ name });
    if (kind === "web") return name ? m.commands_from_web_user({ name }) : m.commands_from_web();
    return m.commands_from_system();
  }

  function what(e: CommandEntry): string {
    const parts = [(actionLabels[e.action] ?? (() => e.action))()];
    if (e.detail.card_id) parts.push(title(e.detail.card_id));
    if (e.detail.level !== undefined && e.detail.level !== null) parts.push(String(e.detail.level));
    if (e.detail.rate !== undefined && e.detail.rate !== null)
      parts.push(m.session_speed_choice({ rate: String(Math.round(e.detail.rate * 100) / 100) }));
    if (e.detail.stream_host) parts.push(e.detail.stream_host);
    return parts.join(" ");
  }

  function line(e: CommandEntry): string {
    const parts = [when.format(e.at)];
    if (!filter.player) parts.push(e.player_name || e.player_id);
    parts.push(what(e), source(e));
    const via = viaLabels[e.source.via];
    if (via && (e.source.kind === "web" || e.source.kind === "system")) parts.push(via());
    if (e.source.client_ip) parts.push(e.source.client_ip);
    parts.push(
      e.result === "sent"
        ? m.commands_result_sent()
        : m.commands_result_not_sent({ code: e.result }),
    );
    return parts.join(" · ");
  }
</script>

<section class="log" class:compact>
  {#if !compact}<p class="hint">{m.commands_help()}</p>{/if}
  {#if !loaded && busy}<p role="status">{m.commands_loading()}</p>{/if}
  {#if failed}<p role="alert">{m.commands_failed()}</p>
    <Button
      variant="quiet"
      label={m.keys_retry()}
      onclick={() => void more(entries.length === 0)}
    />{/if}
  {#if loaded}
    <ol>
      {#each entries as entry (entry.id)}
        <li class:refused={entry.result !== "sent"}>{line(entry)}</li>
      {:else}<li class="hint">{m.commands_empty()}</li>{/each}
    </ol>
    {#if before > 0}<Button
        variant="quiet"
        label={m.commands_older()}
        pending={busy}
        onclick={() => void more()}
      />{/if}
  {/if}
</section>

<style>
  .log {
    display: grid;
    gap: 0.5rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  ol {
    display: grid;
    gap: 0.25rem;
    margin: 0;
    padding-inline-start: 1rem;
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .compact ol {
    font-size: 0.8rem;
    color: var(--text-secondary);
    max-height: 16rem;
    overflow-y: auto;
  }
  .refused {
    color: var(--text-secondary);
  }
</style>
