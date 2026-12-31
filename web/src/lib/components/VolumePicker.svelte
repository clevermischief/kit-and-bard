<script lang="ts">
  // Tap the level wanted. Opening the picker never changes the volume, so a tap while
  // scrolling cannot raise it. Lower, or up to SAFE_RISE steps higher, is sent at once; a
  // bigger jump from a touch needs a second tap on the same level within CONFIRM_MS, while a
  // mouse click sets any level at once (volume-guard.ts).
  import { onDestroy } from "svelte";
  import type { PlayerView } from "../api/types.gen";
  import type { PlayerCommander } from "../player-commander.svelte";
  import { m } from "../paraglide/messages.js";
  import { CONFIRM_MS, needsSecondTap, touchTap } from "../volume-guard";
  import { aboveLimit, dayNightState } from "../day-night";
  import Sheet from "./Sheet.svelte";
  import HeadphoneStatus from "./HeadphoneStatus.svelte";

  let {
    player,
    commander,
    onclose,
  }: { player: PlayerView; commander: PlayerCommander; onclose: () => void } = $props();
  let sheet: Sheet | undefined = $state();
  let armed = $state<number | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const levels = Array.from({ length: 17 }, (_, level) => level);
  const coarse = typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches;
  // The player holds the step at its day or night limit. Levels above the limit it reports
  // now are disabled, since the step would never arrive; above a limit known only from its saved
  // settings they are marked but can still be tried.
  let limit = $derived(dayNightState(player));
  const blocked = (level: number) => player.volume_max !== null && level > player.volume_max;
  onDestroy(() => clearTimeout(timer));

  function pick(level: number, event: MouseEvent) {
    const current = player.volume_step;
    if (current === null || !commander.enabled("volume_set")) return;
    if (needsSecondTap(level, current, armed, touchTap(event, coarse))) {
      armed = level;
      clearTimeout(timer);
      timer = setTimeout(() => {
        armed = null;
      }, CONFIRM_MS);
      return;
    }
    clearTimeout(timer);
    armed = null;
    void commander.send("volume_set", { level });
    sheet?.close();
  }
</script>

<Sheet
  bind:this={sheet}
  title={m.volume_picker_title({ name: player.name || m.player_unnamed() })}
  {onclose}
>
  <div class="picker">
    <HeadphoneStatus {player} help />
    <p class="hint">{coarse ? m.volume_picker_help() : m.volume_picker_help_mouse()}</p>
    {#if limit?.max != null}<p class="limit">
        {limit.mode === "day"
          ? m.volume_picker_limit_day({ max: limit.max })
          : m.volume_picker_limit_night({ max: limit.max })}
      </p>{/if}
    <div class="levels" role="group" aria-label={m.volume_picker_levels()}>
      {#each levels as level (level)}
        <button
          type="button"
          class="level"
          class:current={level === player.volume_step}
          class:armed={level === armed}
          class:over={aboveLimit(level, limit)}
          style={level > 0 ? `--segment:var(--volume-${level})` : undefined}
          aria-pressed={level === player.volume_step}
          aria-label={level === armed
            ? m.volume_picker_confirm({ step: level })
            : aboveLimit(level, limit)
              ? m.volume_level_over({ step: level })
              : m.volume_level({ step: level })}
          disabled={!commander.enabled("volume_set") || blocked(level)}
          onclick={(event) => pick(level, event)}
        >
          {level}
        </button>
      {/each}
    </div>
    <p class="status" role="status">
      {armed === null ? "" : m.volume_picker_again({ step: armed })}
    </p>
  </div>
</Sheet>

<style>
  .picker {
    display: grid;
    gap: 0.75rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .levels {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(3rem, 1fr));
    gap: 0.4rem;
  }
  .level {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
    box-shadow: inset 0 -4px 0 var(--segment, var(--border-subtle));
  }
  .level.current {
    border-color: var(--text-primary);
    border-width: 2px;
  }
  .level.armed {
    outline: 3px solid var(--segment);
    outline-offset: 1px;
  }
  .level:disabled {
    opacity: 0.5;
  }
  .level.over {
    border-style: dashed;
    color: var(--text-secondary);
    box-shadow: none;
  }
  .limit {
    font-size: 0.875rem;
    font-weight: 550;
  }
  .status {
    min-height: 1.4em;
    font-weight: 600;
  }
</style>
