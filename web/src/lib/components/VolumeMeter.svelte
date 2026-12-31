<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import type { PlayerView } from "../api/types.gen";
  import { activeVolumeMax, type DayNightFacts } from "../day-night";
  import { displayedVolume, volumeLimitLabel } from "../player-presentation";
  // The player page's meter; the jukebox page passes its own player with the same fields.
  let { player }: { player: DayNightFacts & Pick<PlayerView, "volume"> } = $props();
  let step = $derived(displayedVolume(player));
  let max = $derived(activeVolumeMax(player));
  let limit = $derived(volumeLimitLabel(player));
</script>

<div
  class="volume-meter"
  role="img"
  aria-label={[step === null ? m.volume_unknown() : m.volume_level({ step }), limit]
    .filter(Boolean)
    .join(". ")}
>
  <div class="segments" aria-hidden="true">
    {#each Array.from({ length: 16 }, (_, index) => index + 1) as level (level)}
      <i
        class:filled={step !== null && level <= step}
        class:over={max !== null && level > max}
        style={`--segment:var(--volume-${level})`}
      ></i>
    {/each}
  </div>
  <span aria-hidden="true">
    {step === null ? "—" : step}<small>/16</small>{#if limit}<small class="limit">
        {limit}
      </small>{/if}
  </span>
</div>

<style>
  .volume-meter {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
    flex: 1;
  }
  .segments {
    display: flex;
    gap: 3px;
    height: 20px;
    align-items: end;
    flex: 1;
    filter: brightness(var(--art-brightness, 1));
  }
  i {
    flex: 1;
    min-width: 2px;
    height: 75%;
    border-radius: 3px;
    background: var(--border-subtle);
  }
  i:nth-child(n + 5) {
    height: 85%;
  }
  i:nth-child(n + 10) {
    height: 95%;
  }
  i:nth-child(n + 14) {
    height: 100%;
  }
  i.filled {
    background: var(--segment);
  }
  i.over {
    background: repeating-linear-gradient(135deg, transparent 0 3px, var(--text-secondary) 3px 4px);
  }
  span {
    min-width: 2.8rem;
    font-variant-numeric: tabular-nums;
    font-weight: 600;
  }
  small {
    color: var(--text-secondary);
    font-weight: 400;
  }
  .limit {
    display: block;
    font-size: var(--font-size-min);
  }
</style>
