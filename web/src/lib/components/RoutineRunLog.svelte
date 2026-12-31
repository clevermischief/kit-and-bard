<script lang="ts">
  import { dateTime } from "../time-format";
  // The run log, newest first, with Cancel and Skip step on a run that is going. It reloads
  // when a routine event arrives (refresh changes).
  import type { RoutineRunView } from "../api/types.gen";
  import { active, getRuns, steerRun } from "../routines";
  import { detailLabel, stepLabel, statusLabel, timedNote } from "../routine-labels";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { players, refresh }: { players: { id: string; name: string }[]; refresh: number } = $props();
  const id = $props.id();
  let player = $state("");
  let runs = $state<RoutineRunView[]>([]);
  let more = $state(false),
    busy = $state(false),
    failed = $state(false);
  let steering = $state<number | null>(null);
  const dates = dateTime({ dateStyle: "medium", timeStyle: "short" });
  const times = dateTime({ timeStyle: "short" });
  const playerName = (pid: string) => players.find((p) => p.id === pid)?.name || m.player_unnamed();

  async function load(append = false) {
    busy = true;
    failed = false;
    try {
      const page = await getRuns(player, append ? runs.at(-1) : undefined);
      runs = append ? [...runs, ...page.runs] : page.runs;
      more = page.runs.length === 30;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  $effect(() => {
    void refresh;
    void player;
    const timer = setTimeout(() => void load(), 250); // several events in a burst load once
    return () => clearTimeout(timer);
  });

  async function steer(run: RoutineRunView, action: "cancel" | "skip") {
    steering = run.id;
    try {
      await steerRun(run.id, action);
    } catch {
      /* the reload shows the run as it is */
    } finally {
      steering = null;
      void load();
    }
  }
</script>

<section class="log" aria-labelledby={id + "-title"}>
  <div class="head">
    <h3 id={id + "-title"}>{m.routine_log_title()}</h3>
    <select aria-label={m.routine_log_player()} bind:value={player}>
      <option value="">{m.routine_log_all_players()}</option>
      {#each players as p (p.id)}<option value={p.id}>{p.name || m.player_unnamed()}</option>{/each}
    </select>
  </div>
  {#if failed}<p role="alert" class="hint">{m.routine_log_failed()}</p>{/if}
  {#if !busy && !failed && runs.length === 0}<p class="hint">{m.routine_log_empty()}</p>{/if}
  <ul>
    {#each runs as run (run.id)}
      <li class:going={active(run.status)}>
        <div class="line">
          <strong>{run.name}</strong>
          <span class="status status-{run.status}">{statusLabel(run.status)}</span>
        </div>
        <p class="meta">
          {playerName(run.player_id)} · {dates.format(run.started_at)}{#if !run.scheduled}
            · {m.routine_log_manual()}{/if}
        </p>
        {#if active(run.status) && run.step >= 0 && run.step_type}
          <p class="meta">
            {m.routine_log_step({
              step: run.step + 1,
              count: run.step_count,
              kind: stepLabel(run.step_type),
            })}
          </p>
        {/if}
        {#if run.detail}<p class="meta">{detailLabel(run.detail)}</p>{/if}
        {#if run.notes.length > 0}<ul class="notes">
            {#each run.notes as note, i (i)}<li>{timedNote(note, times)}</li>{/each}
          </ul>{/if}
        {#if active(run.status)}
          <div class="actions">
            <Button
              label={m.routine_skip_step()}
              disabled={steering !== null || run.status !== "running"}
              pending={steering === run.id}
              onclick={() => void steer(run, "skip")}
            />
            <Button
              variant="danger"
              label={m.routine_cancel_run()}
              disabled={steering !== null}
              onclick={() => void steer(run, "cancel")}
            />
          </div>
        {/if}
      </li>
    {/each}
  </ul>
  {#if more}<Button
      label={m.routine_log_more()}
      pending={busy}
      onclick={() => void load(true)}
    />{/if}
</section>

<style>
  .log {
    display: grid;
    gap: 0.75rem;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.2rem;
    font-weight: 700;
  }
  select {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    max-width: 100%;
  }
  ul {
    display: grid;
    gap: 0.5rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  li {
    display: grid;
    gap: 0.2rem;
    padding: 0.7rem 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  li.going {
    border-inline-start: 4px solid var(--accent-kit);
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 0.5rem;
    overflow-wrap: anywhere;
  }
  .status {
    font-size: 0.8rem;
    font-weight: 650;
    color: var(--text-secondary);
  }
  .status-running,
  .status-waiting {
    color: var(--accent-kit);
  }
  .status-failed {
    color: var(--status-error);
  }
  .meta,
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .notes {
    gap: 0.1rem;
    padding-inline-start: 1rem;
    list-style: disc;
  }
  .notes li {
    display: list-item;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-top: 0.35rem;
  }
</style>
