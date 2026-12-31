<script lang="ts">
  // Name, days, start times and players of a routine. Times are the server's clock.
  import type { RoutineInput } from "../api/types.gen";
  import { toggleDay } from "../routines";
  import { weekdayNames } from "../routine-labels";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    input = $bindable(),
    players,
    maxTimes,
  }: { input: RoutineInput; players: { id: string; name: string }[]; maxTimes: number } = $props();
  const id = $props.id();
  const days = weekdayNames();

  function togglePlayer(player: string, on: boolean) {
    input.players = on ? [...input.players, player] : input.players.filter((p) => p !== player);
  }
</script>

<div class="schedule">
  <label for={id + "-name"}>{m.routine_name()}</label>
  <input
    id={id + "-name"}
    maxlength="60"
    required
    bind:value={input.name}
    placeholder={m.routine_name_placeholder()}
  />
  <label class="check">
    <input type="checkbox" bind:checked={input.enabled} />
    {m.routine_enabled()}
  </label>

  <fieldset>
    <legend>{m.routine_days()}</legend>
    <div class="days">
      {#each days as day, i (i)}
        <button
          type="button"
          class="day"
          aria-pressed={input.days[i] === "1"}
          onclick={() => (input.days = toggleDay(input.days, i))}
        >
          {day}
        </button>
      {/each}
    </div>
  </fieldset>

  <fieldset>
    <legend>{m.routine_times()}</legend>
    <p class="hint">{m.routine_times_hint()}</p>
    <div class="times">
      {#each input.times as time, i (i)}
        <span class="time">
          <input
            type="time"
            aria-label={m.routine_time_number({ number: i + 1 })}
            bind:value={() => time, (value) => (input.times[i] = value)}
          />
          <Button
            iconOnly
            icon="close"
            variant="quiet"
            label={m.routine_time_remove()}
            onclick={() => (input.times = input.times.filter((_, j) => j !== i))}
          />
        </span>
      {/each}
      {#if input.times.length < maxTimes}<Button
          icon="plus"
          label={m.routine_time_add()}
          onclick={() => (input.times = [...input.times, "19:00"])}
        />{/if}
    </div>
    {#if input.times.length === 0}<p class="hint">{m.routine_no_times()}</p>{/if}
  </fieldset>

  <fieldset>
    <legend>{m.routine_players()}</legend>
    {#each players as player (player.id)}
      <label class="check">
        <input
          type="checkbox"
          checked={input.players.includes(player.id)}
          onchange={(event) => togglePlayer(player.id, event.currentTarget.checked)}
        />
        {player.name || m.player_unnamed()}
      </label>
    {/each}
    {#if players.length === 0}<p class="hint">{m.routine_no_players()}</p>{/if}
  </fieldset>
</div>

<style>
  .schedule {
    display: grid;
    gap: 0.6rem;
  }
  label,
  legend {
    font-size: 0.85rem;
    font-weight: 600;
  }
  fieldset {
    display: grid;
    gap: 0.4rem;
    border: 0;
    padding: 0;
    margin: 0;
  }
  input:not([type="checkbox"]) {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    max-width: 100%;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
    font-weight: 500;
  }
  .days {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  .day {
    min-width: 3rem;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 600;
  }
  .day[aria-pressed="true"] {
    background: var(--accent-kit);
    border-color: var(--accent-kit);
    color: var(--text-on-accent);
  }
  .times {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .time {
    display: inline-flex;
    align-items: center;
    gap: 0.15rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 400;
  }
</style>
