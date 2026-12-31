<script lang="ts">
  // The fields of one step. Times are entered in minutes and saved in seconds; the server
  // checks every bound again.
  import type { LibraryCard, RoutineView, Step } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import RoutineCardPicker from "./RoutineCardPicker.svelte";

  let {
    step = $bindable(),
    cards,
    favourites,
    routines,
    self,
  }: {
    step: Step;
    cards: LibraryCard[];
    favourites: ReadonlySet<string>;
    routines: RoutineView[];
    self: number;
  } = $props();
  const id = $props.id();
  const others = $derived(routines.filter((r) => r.id !== self));
  const levels = Array.from({ length: 17 }, (_, i) => i);

  const minutes = (seconds: number | undefined) => Math.round((seconds ?? 0) / 60);
  function setMinutes(key: "seconds" | "after_seconds", value: number) {
    step[key] = Number.isFinite(value) ? Math.round(value * 60) : 0;
  }
</script>

<div class="fields">
  {#if step.type === "volume" || step.type === "ramp"}
    {#if step.type === "ramp"}
      <label for={id + "-from"}>{m.routine_ramp_from()}</label>
      <select
        id={id + "-from"}
        value={step.from ?? ""}
        onchange={(event) => {
          const v = event.currentTarget.value;
          if (v === "") delete step.from;
          else step.from = Number(v);
        }}
      >
        <option value="">{m.routine_ramp_current()}</option>
        {#each levels as level (level)}<option value={level}>{level}</option>{/each}
      </select>
    {/if}
    <label for={id + "-level"}>
      {step.type === "ramp" ? m.routine_ramp_to() : m.routine_volume_level()}
      <output>{step.level ?? 0}/16</output>
    </label>
    <input id={id + "-level"} type="range" min="0" max="16" step="1" bind:value={step.level} />
    {#if step.type === "ramp"}
      <label for={id + "-minutes"}>{m.routine_ramp_minutes()}</label>
      <input
        id={id + "-minutes"}
        type="number"
        min="1"
        max="60"
        value={minutes(step.seconds)}
        oninput={(event) => setMinutes("seconds", event.currentTarget.valueAsNumber)}
      />
    {/if}
    <p class="hint">{m.routine_volume_hint()}</p>
  {:else if step.type === "light"}
    <label for={id + "-colour"}>{m.routine_light_colour()}</label>
    <input id={id + "-colour"} type="color" bind:value={step.colour} />
    <p class="hint">{m.routine_light_hint()}</p>
  {:else if step.type === "play" || step.type === "next"}
    <RoutineCardPicker bind:step {cards} {favourites} chapters={step.type === "play"} />
    <label class="check">
      <input type="checkbox" bind:checked={step.wait} />
      {step.type === "next" ? m.routine_wait_chapter() : m.routine_wait_end()}
    </label>
    {#if step.type === "next"}<p class="hint">{m.routine_next_hint()}</p>{/if}
  {:else if step.type === "wait" || step.type === "sleep"}
    <label for={id + "-duration"}>
      {step.type === "wait" ? m.routine_wait_minutes() : m.routine_sleep_minutes()}
    </label>
    <input
      id={id + "-duration"}
      type="number"
      min="1"
      max={step.type === "wait" ? 180 : 720}
      value={minutes(step.seconds)}
      oninput={(event) => setMinutes("seconds", event.currentTarget.valueAsNumber)}
    />
    {#if step.type === "sleep"}<p class="hint">{m.routine_sleep_hint()}</p>{/if}
  {:else if step.type === "pauses"}
    <label for={id + "-pauses"}>{m.routine_pauses_count()}</label>
    <input id={id + "-pauses"} type="number" min="1" max="20" bind:value={step.pauses} />
    <label for={id + "-press"}>{m.routine_pauses_press()}</label>
    <input
      id={id + "-press"}
      type="number"
      min="1"
      max="60"
      value={minutes(step.seconds)}
      oninput={(event) => setMinutes("seconds", event.currentTarget.valueAsNumber)}
    />
    <label for={id + "-after"}>{m.routine_pauses_after()}</label>
    <input
      id={id + "-after"}
      type="number"
      min="0"
      max="180"
      value={minutes(step.after_seconds)}
      oninput={(event) => setMinutes("after_seconds", event.currentTarget.valueAsNumber)}
    />
    <p class="hint">{m.routine_pauses_hint()}</p>
  {:else if step.type === "routine"}
    <label for={id + "-routine"}>{m.routine_run_other()}</label>
    <select
      id={id + "-routine"}
      value={step.routine_id ?? 0}
      onchange={(event) => (step.routine_id = Number(event.currentTarget.value))}
    >
      <option value={0} disabled>{m.routine_choose_routine()}</option>
      {#each others as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
    </select>
    <p class="hint">{m.routine_run_other_hint()}</p>
  {:else if step.type === "stop"}
    <p class="hint">{m.routine_stop_hint()}</p>
  {/if}
</div>

<style>
  .fields {
    display: grid;
    gap: 0.35rem;
  }
  label {
    font-size: 0.85rem;
    font-weight: 600;
  }
  output {
    font-weight: 400;
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
  }
  input:not([type="checkbox"]):not([type="range"]),
  select {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    max-width: 100%;
  }
  input[type="number"] {
    width: 7rem;
  }
  input[type="range"] {
    accent-color: var(--accent-kit);
  }
  input[type="color"] {
    width: 4rem;
    padding: 0.2rem;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
    font-weight: 500;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
