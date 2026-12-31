<script lang="ts">
  // A parent's per-card stream time limit: off by default, an explicit exception to the
  // child's choice. The server applies it as the player's own sleep timer.
  import { onMount } from "svelte";
  import { STREAM_LIMIT_CHOICES, getStreamLimit, setStreamLimit } from "../streams";
  import { m } from "../paraglide/messages.js";

  let { cardID }: { cardID: string } = $props();
  let minutes = $state<number | null>(null);
  let saving = $state(false),
    saved = $state(false),
    failed = $state(false);
  let choices = $derived(
    minutes === null || (STREAM_LIMIT_CHOICES as readonly number[]).includes(minutes)
      ? [...STREAM_LIMIT_CHOICES]
      : [...STREAM_LIMIT_CHOICES, minutes].sort((a, b) => a - b),
  );

  async function change(value: number) {
    saving = true;
    saved = false;
    failed = false;
    try {
      minutes = await setStreamLimit(cardID, value);
      saved = true;
    } catch {
      failed = true;
    } finally {
      saving = false;
    }
  }
  onMount(() => {
    const controller = new AbortController();
    getStreamLimit(cardID, controller.signal)
      .then((value) => {
        minutes = value;
      })
      .catch(() => {
        failed = true;
      });
    return () => controller.abort();
  });
</script>

<section class="limit" aria-labelledby="stream-limit-heading">
  <h3 id="stream-limit-heading">{m.stream_limit_title()}</h3>
  <p class="help">{m.stream_limit_help()}</p>
  <div class="row">
    <select
      aria-labelledby="stream-limit-heading"
      disabled={minutes === null || saving}
      value={minutes ?? 0}
      onchange={(event) => void change(Number(event.currentTarget.value))}
    >
      {#each choices as choice (choice)}<option value={choice}>
          {choice === 0
            ? m.stream_limit_off()
            : m.stream_limit_minutes({ minutes: String(choice) })}
        </option>{/each}
    </select>
    <span role="status" class:error={failed}>
      {failed ? m.stream_limit_failed() : saved ? m.stream_limit_saved() : ""}
    </span>
  </div>
</section>

<style>
  h3 {
    font-size: 1.1rem;
    font-weight: 650;
    margin-block: 1.2rem 0.4rem;
  }
  .help {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin-bottom: 0.5rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  select {
    min-height: var(--hit-target);
    padding: 0.4rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  span {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .error {
    color: var(--status-error);
  }
</style>
