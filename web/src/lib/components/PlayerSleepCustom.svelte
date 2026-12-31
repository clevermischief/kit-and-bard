<script lang="ts">
  import { onMount } from "svelte";
  import type { PlayerCommander } from "../player-commander.svelte";
  import { sleepMinutesSeconds } from "../player-presentation";
  import { secondsUntil } from "../player-sleep-light";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";

  // The Custom sleep timer: a number of minutes, or the next time the clock shows a chosen time.
  // One choice, one field and one button, so only one of the two can be set.
  let { commander }: { commander: PlayerCommander } = $props();
  let by: "minutes" | "time" = $state("minutes");
  let minutes: number | null = $state(45);
  let until = $state("");
  let badTime = $state(false);
  let minutesSeconds = $derived(sleepMinutesSeconds(minutes));
  let off = $derived(!commander.enabled("sleep_timer"));
  let input: HTMLInputElement | undefined = $state();
  const id = $props.id();

  // Opening moves focus to the minutes, so the field is announced and ready to type in.
  onMount(() => input?.focus());

  function setMinutes() {
    if (minutesSeconds !== null) void commander.send("sleep_timer", { seconds: minutesSeconds });
  }
  function setTime() {
    const seconds = secondsUntil(until, new Date());
    badTime = seconds === null;
    if (seconds !== null) void commander.send("sleep_timer", { seconds });
  }
</script>

<div class="custom" role="group" aria-label={m.sleep_custom_short()}>
  <div class="choice" role="radiogroup" aria-label={m.sleep_custom()}>
    <label>
      <input type="radio" name={id + "-by"} value="minutes" bind:group={by} />
      <span>{m.sleep_custom_for()}</span>
    </label>
    <label>
      <input type="radio" name={id + "-by"} value="time" bind:group={by} />
      <span>{m.sleep_custom_until()}</span>
    </label>
  </div>
  {#if by === "minutes"}
    <div class="row">
      <label for={id + "-minutes"}>{m.sleep_custom_label()}</label>
      <input
        bind:this={input}
        id={id + "-minutes"}
        type="number"
        inputmode="numeric"
        min="1"
        max="720"
        step="1"
        bind:value={minutes}
        aria-invalid={minutesSeconds === null}
      />
      <ControlButton
        label={m.sleep_custom_set({ minutes: minutes ?? 0 })}
        text={m.sleep_until_set()}
        disabled={off || minutesSeconds === null}
        pending={minutesSeconds !== null && commander.isPending("sleep_timer", minutesSeconds)}
        onactivate={setMinutes}
      />
    </div>
    {#if minutesSeconds === null}<p role="alert">{m.sleep_custom_invalid()}</p>{/if}
  {:else}
    <div class="row">
      <label for={id + "-until"}>{m.sleep_until_label()}</label>
      <input
        id={id + "-until"}
        type="time"
        bind:value={until}
        oninput={() => (badTime = false)}
        aria-describedby={id + "-hint"}
      />
      <ControlButton label={m.sleep_until_set()} disabled={off || !until} onactivate={setTime} />
    </div>
    {#if badTime}<p role="alert">{m.sleep_until_invalid()}</p>{/if}
    <p id={id + "-hint"}>{m.sleep_until_hint()}</p>
  {/if}
</div>

<style>
  .custom {
    display: grid;
    gap: 0.6rem;
    min-width: 0;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    font-size: 0.875rem;
  }
  .choice {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.4rem;
  }
  .choice label {
    position: relative;
    display: grid;
    place-items: center;
    min-height: var(--hit-target);
    padding: 0.35rem 0.6rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    text-align: center;
    cursor: pointer;
  }
  .choice label:has(input:checked) {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
    font-weight: 600;
  }
  .choice label:has(input:focus-visible) {
    outline: 2px solid var(--accent-kit);
    outline-offset: 2px;
  }
  .choice input {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    margin: 0;
    opacity: 0;
    cursor: pointer;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .row input {
    min-width: 5.5rem;
    max-width: 9rem;
    min-height: var(--hit-target);
    padding-inline: 0.6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .row input[type="number"] {
    width: 5.5rem;
  }
  p {
    font-size: 0.8rem;
    color: var(--text-secondary);
  }
</style>
