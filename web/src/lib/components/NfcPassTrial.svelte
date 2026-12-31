<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  let { listening }: { listening: boolean } = $props();
  let phase = $state<"idle" | "forward" | "return" | "done">("idle");
  let forward = $state(0),
    back = $state<number | null>(null),
    repeats = $state(0),
    other = $state(0);
  let started = 0,
    seconds = $state(0);
  let vibrate = $state(false);
  const canVibrate = typeof navigator !== "undefined" && typeof navigator.vibrate === "function";
  const measuring = $derived(phase === "forward" || phase === "return");
  const seen = new SvelteSet<string>();

  // These IDs belong to one trial. A second layout can use the same cards while the family review stays intact.
  export function observe(id?: string) {
    if (!measuring) return;
    if (!id) {
      other++;
      return;
    }
    if (seen.has(id)) {
      repeats++;
      return;
    }
    seen.add(id);
    if (back === null) forward++;
    else back++;
    if (vibrate && canVibrate) {
      try {
        navigator.vibrate(40);
      } catch {
        /* The browser or phone may suppress vibration. */
      }
    }
  }

  export function finish() {
    if (!measuring) return;
    seconds = (performance.now() - started) / 1000;
    phase = "done";
    seen.clear();
  }

  export function clear() {
    phase = "idle";
    seen.clear();
  }

  function advance() {
    if (!listening) return;
    if (phase === "return") return finish();
    if (phase === "forward") {
      back = 0;
      phase = "return";
      return;
    }
    seen.clear();
    forward = 0;
    back = null;
    repeats = 0;
    other = 0;
    started = performance.now();
    phase = "forward";
  }
</script>

{#if listening || phase === "done"}
  <details class="trial">
    <summary>{m.scan_pass_trial()}</summary>
    <p>{m.scan_pass_help()}</p>
    {#if phase !== "idle"}
      <dl>
        <div>
          <dt>{m.scan_pass_forward()}</dt>
          <dd>{forward}</dd>
        </div>
        {#if back !== null}<div>
            <dt>{m.scan_pass_return()}</dt>
            <dd>{back}</dd>
          </div>{/if}
        <div>
          <dt>{m.scan_pass_repeats()}</dt>
          <dd>{repeats}</dd>
        </div>
        {#if other}<div>
            <dt>{m.scan_pass_other()}</dt>
            <dd>{other}</dd>
          </div>{/if}
        {#if phase === "done"}<div>
            <dt>{m.scan_pass_elapsed()}</dt>
            <dd>
              {m.scan_pass_seconds({
                n: seconds.toLocaleString(getLocale(), { maximumFractionDigits: 1 }),
              })}
            </dd>
          </div>{/if}
      </dl>
    {/if}
    {#if listening}
      {#if canVibrate}<label>
          <input
            type="checkbox"
            bind:checked={vibrate}
            disabled={measuring}
          />{m.scan_pass_vibrate()}
        </label>{/if}
      <button type="button" onclick={advance}>
        {phase === "forward"
          ? m.scan_pass_turn()
          : phase === "return"
            ? m.scan_pass_finish()
            : m.scan_pass_start()}
      </button>
    {/if}
  </details>
{/if}

<style>
  .trial {
    margin-block: 0.75rem;
  }
  summary,
  label {
    align-content: center;
    min-height: var(--hit-target);
    cursor: pointer;
  }
  label {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  p,
  dt {
    color: var(--text-secondary);
  }
  p {
    margin: 0.25rem 0 0.5rem;
  }
  dl {
    margin: 0.5rem 0;
    max-width: 26rem;
  }
  dl div {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding-block: 0.2rem;
  }
  dd {
    margin: 0;
    font-variant-numeric: tabular-nums;
  }
  button {
    min-height: var(--hit-target);
    padding: 0.4rem 0.8rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
</style>
