<script lang="ts">
  // Who listened: each listening session of a day or a week, with the children's names
  // to tap. The dashboard guesses from the children linked to the player; a tap saves the
  // family's own answer. A record for the family only: never read for picks.
  import type { Listener } from "../api/types.gen";
  import { groupByDay } from "../history";
  import { childFromSlug, childSlug } from "../activity-route";
  import {
    getHeardSessions,
    saveHeard,
    whoListened,
    type Session,
    type HeardRange,
  } from "../heard";
  import { getListeners } from "../listeners";
  import { m } from "../paraglide/messages.js";
  import { dateTime } from "../time-format";
  import EmptyState from "./EmptyState.svelte";
  import Notice from "./Notice.svelte";

  // child comes from the address; onchoose tells it which child is shown.
  let {
    shells,
    child = "",
    onchoose,
  }: {
    shells: ReadonlyMap<string, string>;
    child?: string;
    onchoose?: (child: string) => void;
  } = $props();
  let linked = false;
  let range = $state<HeardRange | "auto">("auto");
  let result = $state<Awaited<ReturnType<typeof getHeardSessions>> | null>(null);
  let saving = $state(false);
  let selectedRange = $derived(range === "auto" ? result?.range : range);
  let who = $state(0);
  let listeners = $state<Listener[]>([]);
  let saved = $state<ReadonlyMap<string, number[]>>(new Map());
  let loading = $state(true),
    failed = $state<"" | "load" | "size">(""),
    saveFailed = $state(false);
  let times = $derived(dateTime({ timeStyle: "short", timeZone: result?.timezone }));
  const days = dateTime({ weekday: "long", month: "short", day: "numeric", timeZone: "UTC" });

  $effect(() => {
    const choice = range,
      controller = new AbortController();
    loading = true;
    failed = "";
    void (async () => {
      try {
        const [people, view] = await Promise.all([
          getListeners(),
          getHeardSessions(choice, controller.signal),
        ]);
        if (controller.signal.aborted) return;
        listeners = people.listeners;
        saved = view.saved;
        result = view;
        if (!linked) {
          linked = true;
          who = childFromSlug(child, listeners);
        }
      } catch (error) {
        if (!controller.signal.aborted)
          failed =
            error instanceof Error && error.message === "history_report_too_large"
              ? "size"
              : "load";
      } finally {
        if (!controller.signal.aborted) loading = false;
      }
    })();
    return () => controller.abort();
  });

  let all = $derived(
    (result?.sessions ?? []).map((session) => ({
      session,
      heard: whoListened(session, saved, listeners),
    })),
  );
  let shown = $derived(who === 0 ? all : all.filter((item) => item.heard.ids.includes(who)));
  let groups = $derived(
    groupByDay(
      shown.map((item) => ({ ...item, started_at: item.session.started_at })),
      (item) => item.session.day,
    ),
  );
  let minutes = $derived(
    Math.round(
      shown.reduce((sum, item) => sum + item.session.ended_at - item.session.started_at, 0) /
        60_000,
    ),
  );

  function pick(id: number) {
    who = id;
    const kid = listeners.find((item) => item.id === id);
    onchoose?.(kid ? childSlug(kid.name) : "");
  }

  // A tap on a guessed name confirms the guess; once saved, a tap on a name
  // adds or removes that child.
  async function toggle(
    session: Session,
    heard: { ids: readonly number[]; guessed: boolean },
    id: number,
  ) {
    if (saving || !session.editable) return;
    saving = true;
    const ids = heard.ids;
    const next =
      heard.guessed && ids.includes(id)
        ? [...ids]
        : ids.includes(id)
          ? ids.filter((item) => item !== id)
          : [...ids, id].sort((a, b) => a - b);
    const before = saved;
    saved = new Map([...saved, ...session.entries.map((entry) => [entry, next] as const)]);
    saveFailed = false;
    try {
      await saveHeard(session.entries, next);
    } catch {
      saved = before;
      saveFailed = true;
    } finally {
      saving = false;
    }
  }
  function dayTitle(day: string): string {
    return day === result?.today
      ? m.history_today()
      : day === result?.yesterday
        ? m.heard_yesterday()
        : days.format(new Date(`${day}T12:00:00Z`));
  }
</script>

<p class="intro">{m.heard_intro()}</p>
<div class="chips" role="radiogroup" aria-label={m.history_range()}>
  {#each [["today", m.history_today], ["yesterday", m.heard_yesterday], ["week", m.heard_week]] as const as [key, label] (key)}
    <button
      type="button"
      role="radio"
      disabled={saving}
      aria-checked={selectedRange === key}
      class:chosen={selectedRange === key}
      onclick={() => (range = key)}
    >
      {label()}
    </button>
  {/each}
</div>
{#if listeners.length > 1}
  <div class="chips" role="radiogroup" aria-label={m.heard_filter()}>
    <button
      type="button"
      role="radio"
      aria-checked={who === 0}
      class:chosen={who === 0}
      onclick={() => pick(0)}
    >
      {m.heard_everyone()}
    </button>
    {#each listeners as listener (listener.id)}<button
        type="button"
        role="radio"
        aria-checked={who === listener.id}
        class:chosen={who === listener.id}
        onclick={() => pick(listener.id)}
      >
        {listener.name}
      </button>{/each}
  </div>
{/if}
{#if failed}<Notice tone="error">
    {failed === "size" ? m.history_report_too_large() : m.heard_failed()}
  </Notice>{/if}
{#if saveFailed}<Notice tone="error">{m.heard_save_failed()}</Notice>{/if}
{#if loading}<p role="status" class="muted">{m.history_loading()}</p>
{:else if !failed && listeners.length === 0}<EmptyState title={m.heard_tab()}>
    {m.heard_no_listeners()}
  </EmptyState>
{:else if !failed && shown.length === 0}<p class="muted">{m.heard_none()}</p>
{:else if !failed}
  <p class="total">
    {shown.length === 1
      ? m.heard_total_one({ minutes: String(minutes) })
      : m.heard_total({ count: String(shown.length), minutes: String(minutes) })}
  </p>
  {#each groups as group (group.day)}
    <h3 class="day">{dayTitle(group.day)}</h3>
    <ul class="sessions">
      {#each group.entries as { session, heard } (session.id)}
        <li style={`--shell:${shells.get(session.player_id) ?? "var(--border-subtle)"}`}>
          {#if session.cover_url}<img src={session.cover_url} alt="" loading="lazy" />{:else}<span
              class="art"
              aria-hidden="true"
            ></span>{/if}
          <div class="copy">
            <strong>{session.card_title}</strong>
            <span class="meta">
              <i aria-hidden="true"></i>{session.player_name} · {times.format(
                session.started_at,
              )}–{times.format(session.ended_at)}
            </span>
            <div class="kids" role="group" aria-label={m.heard_who({ title: session.card_title })}>
              {#each listeners as listener (listener.id)}
                {@const on = heard.ids.includes(listener.id)}
                <button
                  type="button"
                  disabled={saving || !session.editable}
                  aria-pressed={on}
                  class:on
                  class:guessed={on && heard.guessed}
                  onclick={() => void toggle(session, heard, listener.id)}
                >
                  {listener.name}
                </button>
              {/each}
              {#if !session.editable}<small>{m.heard_incomplete()}</small>{/if}
              {#if heard.guessed && heard.ids.length}<small>{m.heard_guessed()}</small>{/if}
            </div>
          </div>
        </li>
      {/each}
    </ul>
  {/each}
{/if}

<style>
  .intro,
  .muted,
  .total {
    color: var(--text-secondary);
    font-size: 0.875rem;
    margin-bottom: 0.75rem;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    margin-bottom: 0.75rem;
  }
  .chips button {
    min-height: var(--hit-target);
    padding: 0.35rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    font-size: 0.9rem;
    font-weight: 550;
  }
  .chips .chosen {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .day {
    margin: 1rem 0 0.4rem;
    font-family: var(--font-heading);
    font-size: 1rem;
    font-weight: 700;
  }
  .sessions {
    display: grid;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    overflow: hidden;
  }
  li {
    display: flex;
    gap: 0.75rem;
    padding: 0.6rem 0.75rem;
    border-top: 1px solid var(--border-subtle);
    border-inline-start: 4px solid var(--shell);
  }
  li:first-child {
    border-top: 0;
  }
  img,
  .art {
    flex: none;
    width: 2.6rem;
    aspect-ratio: 250 / 396;
    object-fit: cover;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
  }
  .copy {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 0.2rem;
  }
  strong {
    font-weight: 650;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .meta i {
    width: 0.6rem;
    height: 0.6rem;
    border-radius: 50%;
    background: var(--shell);
    border: 1px solid var(--shell-outline);
  }
  .kids {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
    margin-top: 0.2rem;
  }
  .kids button {
    min-width: var(--hit-target);
    min-height: var(--hit-target);
    padding: 0.2rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 550;
  }
  .kids .on {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 14%, var(--bg-surface));
    color: var(--text-primary);
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .kids .guessed {
    border-style: dashed;
    box-shadow: none;
    background: transparent;
  }
  small {
    color: var(--text-secondary);
    font-size: var(--font-size-min);
  }
</style>
