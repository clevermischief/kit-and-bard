<script lang="ts">
  import { elapsed, livePosition } from "../player-presentation";
  import { m } from "../paraglide/messages.js";

  // Read-only progress. Players report their position every few seconds; in between it counts
  // on locally while playing, and each new report resets it, so it never drifts for long.
  let {
    position,
    duration,
    observedAt,
    playing,
  }: { position: number; duration: number; observedAt: number; playing: boolean } = $props();
  // Primitives, so an unrelated update (battery, volume) does not restart the count.
  let reported = $derived(position);
  let reportedAt = $derived(observedAt);
  let base = $derived.by(() => {
    void reportedAt; // a new report restarts the count, even at the same position
    return { position: reported, at: Date.now() };
  });
  let now = $state(Date.now());
  $effect(() => {
    if (!playing) return;
    now = Date.now();
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  let shown = $derived(livePosition(base.position, duration, playing, now - base.at));
</script>

<div class="track-progress">
  <progress max={duration} value={shown} aria-label={m.player_progress()}></progress>
  <span>{elapsed(shown)}</span><span>{elapsed(duration)}</span>
</div>

<style>
  .track-progress {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 0.3rem;
    font-size: var(--font-size-min);
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
  }
  progress {
    width: 100%;
    height: 6px;
    pointer-events: none;
  }
</style>
