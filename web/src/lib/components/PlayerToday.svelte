<script lang="ts">
  // Every routine planned on this player today, on its page: what ran, what is going now
  // (Stop) and what is still to come (Skip). The tile shows only the next one. It reloads on a
  // routine event (refresh) and each minute, when start times come due.
  import { todaySchedule } from "../routine-today.svelte";
  import { active } from "../routines";
  import { statusLabel } from "../routine-labels";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import PlayerLastRun from "./PlayerLastRun.svelte";

  let { player, refresh }: { player: string; refresh: number } = $props();
  const schedule = todaySchedule(
    () => player,
    () => refresh,
  );
</script>

{#if schedule.failed}<p role="status">{m.routines_failed()}</p>{/if}
{#if schedule.actionFailed}<p role="alert">{m.routine_detail_command_failed()}</p>{/if}

<section class="today" aria-labelledby="player-today-heading">
  <h3 id="player-today-heading">{m.player_page_today()}</h3>
  <PlayerLastRun {player} {refresh} />
  {#if schedule.planned.length > 0}<ul>
      {#each schedule.planned as item (`${item.routine_id}-${item.slot}`)}
        <li class:going={active(item.status)}>
          <Icon name="routine" />
          <span class="copy">
            <span class="time">{schedule.clock.format(item.start_at)}</span>
            {item.name}<span class="status">{statusLabel(item.status)}</span>
          </span>
          {#if active(item.status) && item.run_id}<Button
              variant="quiet"
              label={m.routine_cancel_run()}
              pending={schedule.busy}
              onclick={() => void schedule.act(item)}
            />
          {:else if item.status === "upcoming"}<Button
              variant="quiet"
              label={m.routine_skip_tonight()}
              pending={schedule.busy}
              onclick={() => void schedule.act(item)}
            />{/if}
        </li>
      {/each}
    </ul>{/if}
  <a class="more" href="/routines">{m.player_page_all_routines()}</a>
</section>

<style>
  .today {
    display: grid;
    gap: 0.6rem;
  }
  h3 {
    font-weight: 650;
  }
  ul {
    display: grid;
    gap: 0.4rem;
  }
  li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
    padding: 0.25rem 0.5rem 0.25rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    font-size: 0.9rem;
  }
  li.going {
    border-color: var(--accent-kit);
  }
  li :global(svg) {
    flex: none;
    color: var(--accent-kit);
  }
  .copy {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .time {
    font-weight: 650;
    font-variant-numeric: tabular-nums;
  }
  .status {
    display: block;
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .more {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    justify-self: start;
    color: var(--accent-kit);
    font-size: 0.875rem;
    font-weight: 600;
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
</style>
