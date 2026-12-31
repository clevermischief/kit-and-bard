<script lang="ts">
  // How the last finished routine went on this player, kept past midnight so "did bedtime run
  // last night?" has an answer on the player's page.
  import type { RoutineRunView } from "../api/types.gen";
  import { active, getRuns } from "../routines";
  import { detailLabel, statusLabel, timedNote } from "../routine-labels";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  let { player, refresh }: { player: string; refresh: number } = $props();
  let last = $state<RoutineRunView | null>(null);
  const when = new Intl.DateTimeFormat(getLocale(), {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  });
  const time = new Intl.DateTimeFormat(getLocale(), { timeStyle: "short" });
  const DAY = 36 * 3600_000;

  $effect(() => {
    void refresh;
    const id = player;
    let stale = false;
    getRuns(id)
      .then((page) => {
        if (stale) return;
        last =
          page.runs.find((run) => !active(run.status) && Date.now() - run.started_at < DAY) ?? null;
      })
      .catch(() => {
        if (!stale) last = null;
      });
    return () => {
      stale = true;
    };
  });
  let tone = $derived(
    !last ? "" : last.status === "done" ? "ok" : last.status === "failed" ? "error" : "muted",
  );
  // The steps in order, each with its time, ending with how the run finished.
  let steps = $derived(
    last
      ? [
          ...last.notes.map((note) => timedNote(note, time)),
          ...(last.detail
            ? [
                `${last.ended_at ? `${time.format(last.ended_at)} · ` : ""}${detailLabel(last.detail)}`,
              ]
            : []),
        ]
      : [],
  );
</script>

{#if last}
  <p class="last {tone}">
    <span class="head">{m.player_page_last_run()}</span>
    <span>
      {last.name} · {when.format(last.started_at)} · <strong>{statusLabel(last.status)}</strong>
    </span>
    {#if last.detail}<span class="why">{detailLabel(last.detail)}</span>{/if}
  </p>
  {#if last.notes.length}
    <details class="steps">
      <summary>{m.routine_last_run_steps()}</summary>
      <ol>
        {#each steps as step, index (index)}<li>{step}</li>{/each}
      </ol>
    </details>
  {/if}
{/if}

<style>
  .last {
    display: grid;
    gap: 0.15rem;
    padding: 0.5rem 0.75rem;
    border-inline-start: 3px solid var(--border-subtle);
    font-size: 0.875rem;
  }
  .last.ok {
    border-color: var(--status-ok);
  }
  .last.error {
    border-color: var(--status-error);
  }
  .head {
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-weight: 600;
  }
  .why {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .steps {
    padding: 0 0.75rem 0.25rem 1rem;
    font-size: 0.8rem;
    color: var(--text-secondary);
  }
  .steps summary {
    min-height: var(--hit-target);
    display: flex;
    align-items: center;
    cursor: pointer;
    font-weight: 600;
    color: var(--text-primary);
  }
  .steps ol {
    display: grid;
    gap: 0.15rem;
    padding-inline-start: 1rem;
    list-style: decimal;
  }
</style>
