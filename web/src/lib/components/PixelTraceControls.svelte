<script lang="ts">
  // The trace underlay's controls: how strongly the picture shows under the drawing,
  // hiding it for a moment, and removing it.
  import { m } from "../paraglide/messages.js";
  import type { Trace } from "../pixel-trace";
  import Button from "./Button.svelte";

  let { trace = $bindable(), onremove }: { trace: Trace; onremove: () => void } = $props();
</script>

<div class="trace" role="group" aria-label={m.pixel_trace_label()}>
  <label class="strength">
    {m.pixel_trace_strength()}
    <input
      type="range"
      min="10"
      max="100"
      step="5"
      value={Math.round(trace.opacity * 100)}
      disabled={!trace.shown}
      oninput={(e) => (trace.opacity = Number(e.currentTarget.value) / 100)}
    />
  </label>
  <Button
    variant="quiet"
    label={m.pixel_trace_hide()}
    pressed={!trace.shown}
    onclick={() => (trace.shown = !trace.shown)}
  />
  <Button variant="quiet" label={m.pixel_trace_remove()} onclick={onremove} />
</div>

<style>
  .trace {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: center;
    gap: 0.5rem;
    width: min(100%, 28rem);
  }
  .strength {
    display: grid;
    gap: 0.2rem;
    flex: 1 1 10rem;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }
  .strength input {
    width: 100%;
    min-height: var(--hit-target);
    accent-color: var(--accent-kit);
  }
</style>
